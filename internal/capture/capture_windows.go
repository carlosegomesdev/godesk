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
	procGetDesktopWindow    = user32.NewProc("GetDesktopWindow")
	procGetWindowDC         = user32.NewProc("GetWindowDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procCreateDCW           = gdi32.NewProc("CreateDCW")
	procCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
	procSelectObject        = gdi32.NewProc("SelectObject")
	procBitBlt              = gdi32.NewProc("BitBlt")
	procGetDIBits           = gdi32.NewProc("GetDIBits")
	procGdiFlush            = gdi32.NewProc("GdiFlush")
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

// WindowsGDICapturer captures displays using Win32 GDI with automatic legacy-GPU failover.
type WindowsGDICapturer struct {
	mu                 sync.Mutex
	displays           []Display
	pixBuf             []byte
	rgbaImg            *image.RGBA
	preferGetDIBits    bool
	preferPlainSRCCOPY bool

	dibDC     uintptr
	dibBmp    uintptr
	dibOldObj uintptr
	dibBits   unsafe.Pointer
	dibWidth  int
	dibHeight int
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

func (c *WindowsGDICapturer) releaseDIBLocked() {
	if c.dibDC != 0 {
		if c.dibOldObj != 0 {
			_, _, _ = procSelectObject.Call(c.dibDC, c.dibOldObj)
			c.dibOldObj = 0
		}
		_, _, _ = procDeleteDC.Call(c.dibDC)
		c.dibDC = 0
	}
	if c.dibBmp != 0 {
		_, _, _ = procDeleteObject.Call(c.dibBmp)
		c.dibBmp = 0
	}
	c.dibBits = nil
	c.dibWidth = 0
	c.dibHeight = 0
}

func (c *WindowsGDICapturer) ensureDIBLocked(screenDC uintptr, width, height int) error {
	if c.dibDC != 0 && c.dibBmp != 0 && c.dibBits != nil && c.dibWidth == width && c.dibHeight == height {
		return nil
	}
	c.releaseDIBLocked()

	memDC, _, err := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return fmt.Errorf("capture: CreateCompatibleDC failed: %w", err)
	}

	bi := bitmapInfo{
		Header: bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       int32(width),
			Height:      -int32(height), // top-down 32-bit BGRA DIB
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
			SizeImage:   uint32(width * height * 4),
		},
	}

	var bits unsafe.Pointer
	hDib, _, err := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hDib == 0 || bits == nil {
		_, _, _ = procDeleteDC.Call(memDC)
		return fmt.Errorf("capture: CreateDIBSection failed: %w", err)
	}

	oldObj, _, err := procSelectObject.Call(memDC, hDib)
	if oldObj == 0 || oldObj == ^uintptr(0) {
		_, _, _ = procDeleteObject.Call(hDib)
		_, _, _ = procDeleteDC.Call(memDC)
		return fmt.Errorf("capture: SelectObject(DIB) failed: %w", err)
	}

	c.dibDC = memDC
	c.dibBmp = hDib
	c.dibOldObj = oldObj
	c.dibBits = bits
	c.dibWidth = width
	c.dibHeight = height
	return nil
}

func bitBltWithFallback(dstDC, srcDC uintptr, srcX, srcY, width, height int, plainOnly bool) error {
	if !plainOnly {
		ret, _, _ := procBitBlt.Call(
			dstDC,
			0, 0,
			uintptr(width), uintptr(height),
			srcDC,
			uintptr(int32(srcX)), uintptr(int32(srcY)),
			srccopy|captureBlt,
		)
		if ret != 0 {
			return nil
		}
	}
	// Legacy / basic display drivers may reject CAPTUREBLT; use plain SRCCOPY.
	ret2, _, err2 := procBitBlt.Call(
		dstDC,
		0, 0,
		uintptr(width), uintptr(height),
		srcDC,
		uintptr(int32(srcX)), uintptr(int32(srcY)),
		srccopy,
	)
	if ret2 != 0 {
		return nil
	}
	return fmt.Errorf("capture: BitBlt failed: %w", err2)
}

func openPerMonitorDC(deviceName string) (uintptr, func()) {
	if deviceName == "" {
		return 0, nil
	}
	drv, err1 := syscall.UTF16PtrFromString("DISPLAY")
	dev, err2 := syscall.UTF16PtrFromString(deviceName)
	if err1 != nil || err2 != nil {
		return 0, nil
	}
	if monDC, _, _ := procCreateDCW.Call(uintptr(unsafe.Pointer(drv)), uintptr(unsafe.Pointer(dev)), 0, 0); monDC != 0 {
		return monDC, func() { _, _, _ = procDeleteDC.Call(monDC) }
	}
	if monDC, _, _ := procCreateDCW.Call(uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(dev)), 0, 0); monDC != 0 {
		return monDC, func() { _, _, _ = procDeleteDC.Call(monDC) }
	}
	return 0, nil
}

func openDesktopWindowDC() (uintptr, func()) {
	hwnd, _, _ := procGetDesktopWindow.Call()
	if hwnd == 0 {
		return 0, nil
	}
	dc, _, _ := procGetWindowDC.Call(hwnd)
	if dc == 0 {
		return 0, nil
	}
	return dc, func() { _, _, _ = procReleaseDC.Call(hwnd, dc) }
}

func openDisplayDC(d Display) (dc uintptr, srcX, srcY int, release func(), err error) {
	screenDC, _, e := procGetDC.Call(0)
	if screenDC != 0 {
		return screenDC, d.X, d.Y, func() { _, _, _ = procReleaseDC.Call(0, screenDC) }, nil
	}
	if winDC, rel := openDesktopWindowDC(); winDC != 0 {
		return winDC, d.X, d.Y, rel, nil
	}
	if monDC, rel := openPerMonitorDC(d.Name); monDC != 0 {
		return monDC, 0, 0, rel, nil
	}
	return 0, 0, 0, nil, fmt.Errorf("capture: GetDC failed: %w", e)
}

func callGetDIBits(dc, hBmp uintptr, height int, dst []byte, bi *bitmapInfo) bool {
	scanlines, _, _ := procGetDIBits.Call(
		dc,
		hBmp,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&dst[0])),
		uintptr(unsafe.Pointer(bi)),
		dibRGBColors,
	)
	return scanlines != 0
}

func (c *WindowsGDICapturer) captureViaGetDIBitsLocked(screenDC uintptr, srcX, srcY int, d Display, plainOnly bool) ([]byte, bool, error) {
	memDC, _, err := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, false, fmt.Errorf("capture: CreateCompatibleDC failed: %w", err)
	}
	defer procDeleteDC.Call(memDC)

	hBmp, _, err := procCreateCompatibleBmp.Call(screenDC, uintptr(d.Width), uintptr(d.Height))
	if hBmp == 0 {
		return nil, false, fmt.Errorf("capture: CreateCompatibleBitmap failed: %w", err)
	}
	defer procDeleteObject.Call(hBmp)

	oldObj, _, err := procSelectObject.Call(memDC, hBmp)
	if oldObj == 0 || oldObj == ^uintptr(0) {
		return nil, false, fmt.Errorf("capture: SelectObject failed: %w", err)
	}
	bltErr := bitBltWithFallback(memDC, screenDC, srcX, srcY, d.Width, d.Height, plainOnly)
	// MSDN: hBmp MUST be unselected from memDC before calling GetDIBits.
	_, _, _ = procSelectObject.Call(memDC, oldObj)
	if bltErr != nil {
		return nil, false, bltErr
	}

	byteLen := d.Width * d.Height * 4
	if len(c.pixBuf) < byteLen {
		c.pixBuf = make([]byte, byteLen)
	}
	bgra := c.pixBuf[:byteLen]

	bi := bitmapInfo{
		Header: bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       int32(d.Width),
			Height:      -int32(d.Height), // top-down 32-bit BGRA
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
			SizeImage:   uint32(byteLen),
		},
	}

	if callGetDIBits(screenDC, hBmp, d.Height, bgra, &bi) || callGetDIBits(memDC, hBmp, d.Height, bgra, &bi) {
		return bgra, false, nil
	}

	// Retry bottom-up (positive Height) for older drivers that reject negative biHeight.
	bi.Header.Height = int32(d.Height)
	bi.Header.SizeImage = uint32(byteLen)
	if callGetDIBits(screenDC, hBmp, d.Height, bgra, &bi) || callGetDIBits(memDC, hBmp, d.Height, bgra, &bi) {
		return bgra, true, nil
	}
	return nil, false, errors.New("capture: GetDIBits returned 0 scanlines")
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

	screenDC, srcX, srcY, releaseDC, err := openDisplayDC(d)
	if err != nil {
		return nil, err
	}
	defer releaseDC()

	byteLen := d.Width * d.Height * 4
	var (
		bgra     []byte
		bottomUp bool
		lastErr  error
	)

	// Path 1: fast CreateDIBSection + BitBlt + GdiFlush (skipped if adapter previously needed GetDIBits).
	if !c.preferGetDIBits {
		if err := c.ensureDIBLocked(screenDC, d.Width, d.Height); err == nil {
			bltErr := bitBltWithFallback(c.dibDC, screenDC, srcX, srcY, d.Width, d.Height, c.preferPlainSRCCOPY)
			if bltErr == nil {
				_, _, _ = procGdiFlush.Call()
				cand := unsafe.Slice((*byte)(c.dibBits), byteLen)
				if !IsAllZeroRGB(cand) {
					bgra = cand
				} else {
					// On some legacy GPUs BitBlt into a DIBSection succeeds but writes all zeros.
					if monDC, rel := openPerMonitorDC(d.Name); monDC != 0 {
						if errMon := bitBltWithFallback(c.dibDC, monDC, 0, 0, d.Width, d.Height, true); errMon == nil {
							_, _, _ = procGdiFlush.Call()
							if !IsAllZeroRGB(cand) {
								bgra = cand
							}
						}
						rel()
					}
					if bgra == nil {
						// Try legacy GetDIBits path before releasing DIB so cand remains valid if fallback fails.
						if fb, fbBottom, fbErr := c.tryLegacyCaptureLocked(screenDC, srcX, srcY, d); fbErr == nil {
							bgra = fb
							bottomUp = fbBottom
							c.releaseDIBLocked()
							if !IsAllZeroRGB(fb) {
								c.preferGetDIBits = true
							}
						} else {
							// Screen is genuinely black and fallback failed; copy from still-valid cand.
							bgra = cand
						}
					}
				}
			} else {
				lastErr = bltErr
				c.releaseDIBLocked()
			}
		} else {
			lastErr = err
		}
	}

	// Path 2: CreateCompatibleBitmap + GetDIBits with multi-DC & plain-SRCCOPY fallbacks.
	if bgra == nil {
		fb, fbBottom, fbErr := c.tryLegacyCaptureLocked(screenDC, srcX, srcY, d)
		if fbErr != nil {
			c.refreshDisplays()
			if lastErr != nil {
				return nil, fmt.Errorf("%v (fallback: %w)", lastErr, fbErr)
			}
			return nil, fbErr
		}
		bgra = fb
		bottomUp = fbBottom
		if !c.preferGetDIBits && !IsAllZeroRGB(bgra) {
			c.preferGetDIBits = true
		}
	}

	// Reuse RGBA buffer across frames to eliminate 8+ MB per-frame GC allocations.
	if c.rgbaImg == nil || c.rgbaImg.Bounds().Dx() != d.Width || c.rgbaImg.Bounds().Dy() != d.Height {
		c.rgbaImg = image.NewRGBA(image.Rect(0, 0, d.Width, d.Height))
	}
	dst := c.rgbaImg.Pix
	if !bottomUp {
		for i := 0; i < byteLen; i += 4 {
			dst[i+0] = bgra[i+2] // R
			dst[i+1] = bgra[i+1] // G
			dst[i+2] = bgra[i+0] // B
			dst[i+3] = 0xFF      // A
		}
	} else {
		stride := d.Width * 4
		for y := 0; y < d.Height; y++ {
			srcOff := (d.Height - 1 - y) * stride
			dstOff := y * stride
			for x := 0; x < stride; x += 4 {
				dst[dstOff+x+0] = bgra[srcOff+x+2] // R
				dst[dstOff+x+1] = bgra[srcOff+x+1] // G
				dst[dstOff+x+2] = bgra[srcOff+x+0] // B
				dst[dstOff+x+3] = 0xFF             // A
			}
		}
	}
	return c.rgbaImg, nil
}

// tryLegacyCaptureLocked tries GetDIBits across multiple DC strategies for older/low-end GPUs.
func (c *WindowsGDICapturer) tryLegacyCaptureLocked(screenDC uintptr, srcX, srcY int, d Display) ([]byte, bool, error) {
	var (
		bestBuf    []byte
		bestBottom bool
		lastErr    error
	)

	// 1. Primary screenDC with CAPTUREBLT (unless plain SRCCOPY is already preferred).
	if !c.preferPlainSRCCOPY {
		if b, bu, err := c.captureViaGetDIBitsLocked(screenDC, srcX, srcY, d, false); err == nil {
			if !IsAllZeroRGB(b) {
				return b, bu, nil
			}
			bestBuf, bestBottom = b, bu
		} else {
			lastErr = err
		}
	}

	// 2. Primary screenDC with plain SRCCOPY (avoids WDDM 1.x / basic driver CAPTUREBLT issues).
	if b, bu, err := c.captureViaGetDIBitsLocked(screenDC, srcX, srcY, d, true); err == nil {
		if !IsAllZeroRGB(b) {
			c.preferPlainSRCCOPY = true
			return b, bu, nil
		}
		if bestBuf == nil {
			bestBuf, bestBottom = b, bu
		}
	} else {
		lastErr = err
	}

	// 3. Desktop window DC via GetWindowDC(GetDesktopWindow()).
	if winDC, rel := openDesktopWindowDC(); winDC != 0 {
		b, bu, err := c.captureViaGetDIBitsLocked(winDC, d.X, d.Y, d, true)
		rel()
		if err == nil {
			if !IsAllZeroRGB(b) {
				c.preferPlainSRCCOPY = true
				return b, bu, nil
			}
			if bestBuf == nil {
				bestBuf, bestBottom = b, bu
			}
		} else {
			lastErr = err
		}
	}

	// 4. Per-monitor DC via CreateDCW("DISPLAY", deviceName, 0, 0).
	if monDC, rel := openPerMonitorDC(d.Name); monDC != 0 {
		b, bu, err := c.captureViaGetDIBitsLocked(monDC, 0, 0, d, true)
		rel()
		if err == nil {
			if !IsAllZeroRGB(b) {
				c.preferPlainSRCCOPY = true
				return b, bu, nil
			}
			if bestBuf == nil {
				bestBuf, bestBottom = b, bu
			}
		} else {
			lastErr = err
		}
	}

	if bestBuf != nil {
		return bestBuf, bestBottom, nil
	}
	if lastErr == nil {
		lastErr = errors.New("capture: all GDI capture strategies failed")
	}
	return nil, false, lastErr
}

func (c *WindowsGDICapturer) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.releaseDIBLocked()
	return nil
}
