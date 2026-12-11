//go:build windows

package input

import (
	"syscall"
	"unicode/utf16"
	"unsafe"

	"godesk/internal/protocol"
)

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	procSendInput       = user32.NewProc("SendInput")
	procGetSystemMetric = user32.NewProc("GetSystemMetrics")
	procLockWorkStation = user32.NewProc("LockWorkStation")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventfMove        = 0x0001
	mouseEventfLeftDown    = 0x0002
	mouseEventfLeftUp      = 0x0004
	mouseEventfRightDown   = 0x0008
	mouseEventfRightUp     = 0x0010
	mouseEventfMiddleDown  = 0x0020
	mouseEventfMiddleUp    = 0x0040
	mouseEventfXDown       = 0x0080
	mouseEventfXUp         = 0x0100
	mouseEventfWheel       = 0x0800
	mouseEventfHWheel      = 0x1000
	mouseEventfVirtualDesk = 0x4000
	mouseEventfAbsolute    = 0x8000

	xButton1 = 0x0001
	xButton2 = 0x0002

	wheelDelta = 120

	keyEventfExtendedKey = 0x0001
	keyEventfKeyUp       = 0x0002
	keyEventfUnicode     = 0x0004
	keyEventfScancode    = 0x0008

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
)

// Win32 INPUT structs matching 64-bit Windows ABI (40 bytes total).
type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winMouseInputEvent struct {
	typ uint32
	_   uint32 // alignment padding on 64-bit Windows
	mi  mouseInput
}

type winKeybdInputEvent struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte // pad union to match MOUSEINPUT size
}

type WindowsInjector struct{}

func NewInjector() Injector {
	return &WindowsInjector{}
}

func sendMouse(mi mouseInput) {
	ev := winMouseInputEvent{typ: inputMouse, mi: mi}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
}

func sendKeybd(ki keybdInput) {
	ev := winKeybdInputEvent{typ: inputKeyboard, ki: ki}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
}

func toAbsoluteVirtualCoords(x, y int32) (int32, int32) {
	vxRaw, _, _ := procGetSystemMetric.Call(smXVirtualScreen)
	vyRaw, _, _ := procGetSystemMetric.Call(smYVirtualScreen)
	vwRaw, _, _ := procGetSystemMetric.Call(smCXVirtualScreen)
	vhRaw, _, _ := procGetSystemMetric.Call(smCYVirtualScreen)

	vx := int32(vxRaw)
	vy := int32(vyRaw)
	vw := int32(vwRaw)
	vh := int32(vhRaw)
	if vw <= 1 {
		vw = 1920
	}
	if vh <= 1 {
		vh = 1080
	}
	ax := int32((int64(x-vx) * 65535) / int64(vw-1))
	ay := int32((int64(y-vy) * 65535) / int64(vh-1))
	return ax, ay
}

func (w *WindowsInjector) HandleMouse(ev *protocol.MouseEvent) error {
	if ev == nil {
		return nil
	}
	evType := ev.Mask & protocol.MouseTypeMask
	buttons := ev.Mask >> 3

	switch evType {
	case protocol.MouseTypeMove:
		ax, ay := toAbsoluteVirtualCoords(ev.X, ev.Y)
		sendMouse(mouseInput{
			dx:      ax,
			dy:      ay,
			dwFlags: mouseEventfMove | mouseEventfAbsolute | mouseEventfVirtualDesk,
		})

	case protocol.MouseTypeMoveRelative:
		dx, dy := ev.X, ev.Y
		if dx > 10000 {
			dx = 10000
		} else if dx < -10000 {
			dx = -10000
		}
		if dy > 10000 {
			dy = 10000
		} else if dy < -10000 {
			dy = -10000
		}
		sendMouse(mouseInput{dx: dx, dy: dy, dwFlags: mouseEventfMove})

	case protocol.MouseTypeDown:
		if ev.X != 0 || ev.Y != 0 {
			ax, ay := toAbsoluteVirtualCoords(ev.X, ev.Y)
			sendMouse(mouseInput{dx: ax, dy: ay, dwFlags: mouseEventfMove | mouseEventfAbsolute | mouseEventfVirtualDesk})
		}
		switch buttons {
		case protocol.MouseButtonLeft:
			sendMouse(mouseInput{dwFlags: mouseEventfLeftDown})
		case protocol.MouseButtonRight:
			sendMouse(mouseInput{dwFlags: mouseEventfRightDown})
		case protocol.MouseButtonWheel:
			sendMouse(mouseInput{dwFlags: mouseEventfMiddleDown})
		case protocol.MouseButtonBack:
			sendMouse(mouseInput{dwFlags: mouseEventfXDown, mouseData: xButton1})
		case protocol.MouseButtonForward:
			sendMouse(mouseInput{dwFlags: mouseEventfXDown, mouseData: xButton2})
		}

	case protocol.MouseTypeUp:
		switch buttons {
		case protocol.MouseButtonLeft:
			sendMouse(mouseInput{dwFlags: mouseEventfLeftUp})
		case protocol.MouseButtonRight:
			sendMouse(mouseInput{dwFlags: mouseEventfRightUp})
		case protocol.MouseButtonWheel:
			sendMouse(mouseInput{dwFlags: mouseEventfMiddleUp})
		case protocol.MouseButtonBack:
			sendMouse(mouseInput{dwFlags: mouseEventfXUp, mouseData: xButton1})
		case protocol.MouseButtonForward:
			sendMouse(mouseInput{dwFlags: mouseEventfXUp, mouseData: xButton2})
		}

	case protocol.MouseTypeWheel, protocol.MouseTypeTrackpad:
		mult := int32(wheelDelta)
		if evType == protocol.MouseTypeTrackpad {
			mult = 1
		}
		if ev.Y != 0 {
			sendMouse(mouseInput{dwFlags: mouseEventfWheel, mouseData: uint32(ev.Y * mult)})
		}
		if ev.X != 0 {
			sendMouse(mouseInput{dwFlags: mouseEventfHWheel, mouseData: uint32(-ev.X * mult)})
		}
	}
	return nil
}

func (w *WindowsInjector) HandleKey(ev *protocol.KeyEvent) error {
	if ev == nil {
		return nil
	}

	if ev.Seq != "" {
		sendUnicodeString(ev.Seq)
		return nil
	}

	if ev.HasUnicode && ev.Unicode != 0 {
		sendUnicodeRune(rune(ev.Unicode), ev.Down, ev.Press)
		return nil
	}

	if ev.HasControl || ev.ControlKey != protocol.ControlKeyUnknown {
		if ev.ControlKey == protocol.ControlKeyLockScreen {
			_, _, _ = procLockWorkStation.Call()
			return nil
		}
		vk, ext := controlKeyToVK(ev.ControlKey)
		if vk != 0 {
			sendVK(vk, ext, ev.Down, ev.Press)
		}
		return nil
	}

	if ev.HasChr && ev.Chr != 0 {
		if ev.Mode == protocol.KeyboardModeMap {
			sendScancode(uint16(ev.Chr), ev.Down, ev.Press)
		} else if ev.Chr > 0xFFFF {
			sendVK(uint16(ev.Chr>>16), false, ev.Down, ev.Press)
		} else {
			sendUnicodeRune(rune(ev.Chr), ev.Down, ev.Press)
		}
	}
	return nil
}

func sendVK(vk uint16, extended, down, press bool) {
	var baseFlags uint32
	if extended {
		baseFlags |= keyEventfExtendedKey
	}
	if press {
		sendKeybd(keybdInput{wVk: vk, dwFlags: baseFlags})
		sendKeybd(keybdInput{wVk: vk, dwFlags: baseFlags | keyEventfKeyUp})
		return
	}
	if down {
		sendKeybd(keybdInput{wVk: vk, dwFlags: baseFlags})
	} else {
		sendKeybd(keybdInput{wVk: vk, dwFlags: baseFlags | keyEventfKeyUp})
	}
}

func sendScancode(scan uint16, down, press bool) {
	if press {
		sendKeybd(keybdInput{wScan: scan, dwFlags: keyEventfScancode})
		sendKeybd(keybdInput{wScan: scan, dwFlags: keyEventfScancode | keyEventfKeyUp})
		return
	}
	if down {
		sendKeybd(keybdInput{wScan: scan, dwFlags: keyEventfScancode})
	} else {
		sendKeybd(keybdInput{wScan: scan, dwFlags: keyEventfScancode | keyEventfKeyUp})
	}
}

func sendUnicodeRune(r rune, down, press bool) {
	units := utf16.Encode([]rune{r})
	for _, u := range units {
		if press {
			sendKeybd(keybdInput{wScan: u, dwFlags: keyEventfUnicode})
			sendKeybd(keybdInput{wScan: u, dwFlags: keyEventfUnicode | keyEventfKeyUp})
		} else if down {
			sendKeybd(keybdInput{wScan: u, dwFlags: keyEventfUnicode})
		} else {
			sendKeybd(keybdInput{wScan: u, dwFlags: keyEventfUnicode | keyEventfKeyUp})
		}
	}
}

func sendUnicodeString(s string) {
	for _, r := range s {
		sendUnicodeRune(r, true, true)
	}
}

func controlKeyToVK(k protocol.ControlKey) (uint16, bool) {
	switch k {
	case protocol.ControlKeyAlt, protocol.ControlKeyOption:
		return 0xA4, false // VK_LMENU
	case protocol.ControlKeyRAlt:
		return 0xA5, true // VK_RMENU
	case protocol.ControlKeyBackspace:
		return 0x08, false
	case protocol.ControlKeyCapsLock:
		return 0x14, false
	case protocol.ControlKeyControl:
		return 0xA2, false // VK_LCONTROL
	case protocol.ControlKeyRControl:
		return 0xA3, true // VK_RCONTROL
	case protocol.ControlKeyDelete:
		return 0x2E, true
	case protocol.ControlKeyDownArrow:
		return 0x28, true
	case protocol.ControlKeyEnd:
		return 0x23, true
	case protocol.ControlKeyEscape:
		return 0x1B, false
	case protocol.ControlKeyF1:
		return 0x70, false
	case protocol.ControlKeyF2:
		return 0x71, false
	case protocol.ControlKeyF3:
		return 0x72, false
	case protocol.ControlKeyF4:
		return 0x73, false
	case protocol.ControlKeyF5:
		return 0x74, false
	case protocol.ControlKeyF6:
		return 0x75, false
	case protocol.ControlKeyF7:
		return 0x76, false
	case protocol.ControlKeyF8:
		return 0x77, false
	case protocol.ControlKeyF9:
		return 0x78, false
	case protocol.ControlKeyF10:
		return 0x79, false
	case protocol.ControlKeyF11:
		return 0x7A, false
	case protocol.ControlKeyF12:
		return 0x7B, false
	case protocol.ControlKeyHome:
		return 0x24, true
	case protocol.ControlKeyLeftArrow:
		return 0x25, true
	case protocol.ControlKeyMeta:
		return 0x5B, true // VK_LWIN
	case protocol.ControlKeyRWin:
		return 0x5C, true // VK_RWIN
	case protocol.ControlKeyPageDown:
		return 0x22, true
	case protocol.ControlKeyPageUp:
		return 0x21, true
	case protocol.ControlKeyReturn, protocol.ControlKeyNumpadEnt:
		return 0x0D, false
	case protocol.ControlKeyRightArrow:
		return 0x27, true
	case protocol.ControlKeyShift:
		return 0xA0, false // VK_LSHIFT
	case protocol.ControlKeyRShift:
		return 0xA1, true // VK_RSHIFT
	case protocol.ControlKeySpace:
		return 0x20, false
	case protocol.ControlKeyTab:
		return 0x09, false
	case protocol.ControlKeyUpArrow:
		return 0x26, true
	case protocol.ControlKeyInsert:
		return 0x2D, true
	case protocol.ControlKeySnapshot:
		return 0x2C, true
	case protocol.ControlKeyPause:
		return 0x13, false
	case protocol.ControlKeyNumLock:
		return 0x90, true
	case protocol.ControlKeyScroll:
		return 0x91, false
	case protocol.ControlKeyApps:
		return 0x5D, true
	case protocol.ControlKeyNumpad0:
		return 0x60, false
	case protocol.ControlKeyNumpad1:
		return 0x61, false
	case protocol.ControlKeyNumpad2:
		return 0x62, false
	case protocol.ControlKeyNumpad3:
		return 0x63, false
	case protocol.ControlKeyNumpad4:
		return 0x64, false
	case protocol.ControlKeyNumpad5:
		return 0x65, false
	case protocol.ControlKeyNumpad6:
		return 0x66, false
	case protocol.ControlKeyNumpad7:
		return 0x67, false
	case protocol.ControlKeyNumpad8:
		return 0x68, false
	case protocol.ControlKeyNumpad9:
		return 0x69, false
	default:
		return 0, false
	}
}
