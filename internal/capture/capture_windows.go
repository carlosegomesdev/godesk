//go:build windows

package capture

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	gdi32                          = syscall.NewLazyDLL("gdi32.dll")
	procSetProcessDpiAwarenessCtx  = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware         = user32.NewProc("SetProcessDPIAware")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject        = gdi32.NewProc("SelectObject")
	procBitBlt              = gdi32.NewProc("BitBlt")
	procGetDIBits           = gdi32.NewProc("GetDIBits")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
	procDeleteDC            = gdi32.NewProc("DeleteDC")
)

const (
	smCXScreen    = 0
	smCYScreen    = 1
	srccopy       = 0x00CC0020
	captureBlt    = 0x40000000
	biRGB         = 0
	dibRGBColors  = 0
	monInfoFPrim  = 0x00000001
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfoExW struct {
	Size      uint32
	Monitor   winRect
	Work      winRect
	Flags     uint32
	Device    [32]uint16
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

var (
	dpiOnce        sync.Once
	enumMonitorsMu sync.Mutex
	enumResults    []Display
	enumCallback   = syscall.NewCallback(func(hMon, hdcMon, rc, lParam uintptr) uintptr {
		var mi monitorInfoExW
		mi.Size = uint32(unsafe.Sizeof(mi))
		ret, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if ret != 0 {
			name := syscall.UTF16ToString(mi.Device[:])
			if name == "" {
				name = fmt.Sprintf("DISPLAY%d", len(enumResults)+1)
			}
			enumResults = append(enumResults, Display{
				Index:   len(enumResults),
				Name:    name,
				X:       int(mi.Monitor.Left),
				Y:       int(mi.Monitor.Top),
				Width:   int(mi.Monitor.Right - mi.Monitor.Left),
				Height:  int(mi.Monitor.Bottom - mi.Monitor.Top),
				Primary: (mi.Flags & monInfoFPrim) != 0,
				Scale:   1.0,
			})
		}
		return 1
	})
)

// WindowsGDICapturer captures displays using Win32 GDI BitBlt/GetDIBits with zero CGO.
type WindowsGDICapturer struct {
	mu       sync.Mutex
	displays []Display
	pixBuf   []byte
	rgbaImg  *image.RGBA
}

// NewCapturer creates the default Windows screen capturer.
func NewCapturer() (Capturer, error) {
	dpiOnce.Do(func() {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
		if procSetProcessDpiAwarenessCtx.Find() == nil {
			const perMonitorV2 = ^uintptr(3)
			r, _, _ := procSetProcessDpiAwarenessCtx.Call(perMonitorV2)
			if r != 0 {
				return
			}
		}
		_, _, _ = procSetProcessDPIAware.Call()
	})
	c := &WindowsGDICapturer{}
	c.refreshDisplays()
	return c, nil
}

func (c *WindowsGDICapturer) refreshDisplays() {
	enumMonitorsMu.Lock()
	enumResults = nil
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, enumCallback, 0)
	found := make([]Display, len(enumResults))
	copy(found, enumResults)
	enumResults = nil
	enumMonitorsMu.Unlock()

	if len(found) == 0 {
		w, _, _ := procGetSystemMetrics.Call(smCXScreen)
		h, _, _ := procGetSystemMetrics.Call(smCYScreen)
		if w == 0 {
			w = 1280
		}
		if h == 0 {
			h = 720
		}
		found = []Display{{
			Index:   0,
			Name:    "DISPLAY1",
			X:       0,
			Y:       0,
			Width:   int(w),
			Height:  int(h),
			Primary: true,
			Scale:   1.0,
		}}
	}
	c.displays = found
}

func (c *WindowsGDICapturer) Displays() []Display {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refreshDisplays()
	out := make([]Display, len(c.displays))
	copy(out, c.displays)
	return out
}

func (c *WindowsGDICapturer) CaptureRGBA(displayIdx int) (*image.RGBA, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.displays) == 0 {
		c.refreshDisplays()
	}
	if displayIdx < 0 || displayIdx >= len(c.displays) {
		displayIdx = 0
	}
	d := c.displays[displayIdx]
	if d.Width <= 0 || d.Height <= 0 {
		return nil, errors.New("capture: invalid display dimensions")
	}

	screenDC, _, err := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("capture: GetDC failed: %w", err)
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, err := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("capture: CreateCompatibleDC failed: %w", err)
	}
	defer procDeleteDC.Call(memDC)

	hBmp, _, err := procCreateCompatibleBmp.Call(screenDC, uintptr(d.Width), uintptr(d.Height))
	if hBmp == 0 {
		return nil, fmt.Errorf("capture: CreateCompatibleBitmap failed: %w", err)
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, _ := procSelectObject.Call(memDC, hBmp)
	defer procSelectObject.Call(memDC, oldObj)

	ret, _, err := procBitBlt.Call(
		memDC,
		0, 0,
		uintptr(d.Width), uintptr(d.Height),
		screenDC,
		uintptr(int32(d.X)), uintptr(int32(d.Y)),
		srccopy|captureBlt,
	)
	if ret == 0 {
		return nil, fmt.Errorf("capture: BitBlt failed: %w", err)
	}

	bi := bitmapInfo{
		Header: bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       int32(d.Width),
			Height:      -int32(d.Height), // negative = top-down DIB
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
		},
	}

	byteLen := d.Width * d.Height * 4
	if len(c.pixBuf) < byteLen {
		c.pixBuf = make([]byte, byteLen)
	}
	bgra := c.pixBuf[:byteLen]

	scanlines, _, err := procGetDIBits.Call(
		memDC,
		hBmp,
		0,
		uintptr(d.Height),
		uintptr(unsafe.Pointer(&bgra[0])),
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
	)
	if scanlines == 0 {
		return nil, fmt.Errorf("capture: GetDIBits failed: %w", err)
	}

	// Reuse RGBA buffer across frames to eliminate 8+ MB per-frame GC allocations.
	if c.rgbaImg == nil || c.rgbaImg.Bounds().Dx() != d.Width || c.rgbaImg.Bounds().Dy() != d.Height {
		c.rgbaImg = image.NewRGBA(image.Rect(0, 0, d.Width, d.Height))
	}
	dst := c.rgbaImg.Pix
	// Convert BGRA -> RGBA.
	for i := 0; i < byteLen; i += 4 {
		dst[i+0] = bgra[i+2] // R
		dst[i+1] = bgra[i+1] // G
		dst[i+2] = bgra[i+0] // B
		dst[i+3] = 0xFF      // A
	}
	return c.rgbaImg, nil
}

func (c *WindowsGDICapturer) Close() error {
	return nil
}
