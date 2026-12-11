//go:build linux

package input

import (
	"fmt"
	"os/exec"
	"strconv"

	"godesk/internal/protocol"
)

// LinuxInjector uses xdotool (X11) with zero CGO for mouse and keyboard injection.
type LinuxInjector struct {
	hasXdotool bool
}

func NewInjector() Injector {
	_, err := exec.LookPath("xdotool")
	return &LinuxInjector{hasXdotool: err == nil}
}

func (l *LinuxInjector) HandleMouse(ev *protocol.MouseEvent) error {
	if !l.hasXdotool || ev == nil {
		return nil
	}
	evType := ev.Mask & protocol.MouseTypeMask
	buttons := ev.Mask >> 3
	xStr := strconv.Itoa(int(ev.X))
	yStr := strconv.Itoa(int(ev.Y))

	mapBtn := func(b int32) string {
		switch b {
		case protocol.MouseButtonRight:
			return "3"
		case protocol.MouseButtonWheel:
			return "2"
		case protocol.MouseButtonBack:
			return "8"
		case protocol.MouseButtonForward:
			return "9"
		default:
			return "1"
		}
	}

	switch evType {
	case protocol.MouseTypeMove:
		return exec.Command("xdotool", "mousemove", "--sync", xStr, yStr).Run()
	case protocol.MouseTypeMoveRelative:
		return exec.Command("xdotool", "mousemove_relative", "--", xStr, yStr).Run()
	case protocol.MouseTypeDown:
		if ev.X != 0 || ev.Y != 0 {
			_ = exec.Command("xdotool", "mousemove", xStr, yStr).Run()
		}
		return exec.Command("xdotool", "mousedown", mapBtn(buttons)).Run()
	case protocol.MouseTypeUp:
		return exec.Command("xdotool", "mouseup", mapBtn(buttons)).Run()
	case protocol.MouseTypeWheel, protocol.MouseTypeTrackpad:
		if ev.Y > 0 {
			return exec.Command("xdotool", "click", "4").Run()
		} else if ev.Y < 0 {
			return exec.Command("xdotool", "click", "5").Run()
		}
	}
	return nil
}

func (l *LinuxInjector) HandleKey(ev *protocol.KeyEvent) error {
	if !l.hasXdotool || ev == nil {
		return nil
	}
	if ev.Seq != "" {
		return exec.Command("xdotool", "type", "--clearmodifiers", "--", ev.Seq).Run()
	}
	if ev.HasUnicode && ev.Unicode != 0 {
		if ev.Down || ev.Press {
			return exec.Command("xdotool", "type", "--clearmodifiers", "--", string(rune(ev.Unicode))).Run()
		}
		return nil
	}
	if ev.HasControl || ev.ControlKey != protocol.ControlKeyUnknown {
		sym := controlKeyToX11(ev.ControlKey)
		if sym == "" {
			return nil
		}
		if ev.Press {
			return exec.Command("xdotool", "key", sym).Run()
		}
		if ev.Down {
			return exec.Command("xdotool", "keydown", sym).Run()
		}
		return exec.Command("xdotool", "keyup", sym).Run()
	}
	if ev.HasChr && ev.Chr != 0 && (ev.Down || ev.Press) {
		return exec.Command("xdotool", "type", "--", fmt.Sprintf("%c", rune(ev.Chr))).Run()
	}
	return nil
}

func controlKeyToX11(k protocol.ControlKey) string {
	switch k {
	case protocol.ControlKeyAlt, protocol.ControlKeyOption:
		return "Alt_L"
	case protocol.ControlKeyRAlt:
		return "Alt_R"
	case protocol.ControlKeyBackspace:
		return "BackSpace"
	case protocol.ControlKeyCapsLock:
		return "Caps_Lock"
	case protocol.ControlKeyControl:
		return "Control_L"
	case protocol.ControlKeyRControl:
		return "Control_R"
	case protocol.ControlKeyDelete:
		return "Delete"
	case protocol.ControlKeyDownArrow:
		return "Down"
	case protocol.ControlKeyEnd:
		return "End"
	case protocol.ControlKeyEscape:
		return "Escape"
	case protocol.ControlKeyF1:
		return "F1"
	case protocol.ControlKeyF2:
		return "F2"
	case protocol.ControlKeyF3:
		return "F3"
	case protocol.ControlKeyF4:
		return "F4"
	case protocol.ControlKeyF5:
		return "F5"
	case protocol.ControlKeyF6:
		return "F6"
	case protocol.ControlKeyF7:
		return "F7"
	case protocol.ControlKeyF8:
		return "F8"
	case protocol.ControlKeyF9:
		return "F9"
	case protocol.ControlKeyF10:
		return "F10"
	case protocol.ControlKeyF11:
		return "F11"
	case protocol.ControlKeyF12:
		return "F12"
	case protocol.ControlKeyHome:
		return "Home"
	case protocol.ControlKeyLeftArrow:
		return "Left"
	case protocol.ControlKeyMeta:
		return "Super_L"
	case protocol.ControlKeyPageDown:
		return "Page_Down"
	case protocol.ControlKeyPageUp:
		return "Page_Up"
	case protocol.ControlKeyReturn, protocol.ControlKeyNumpadEnt:
		return "Return"
	case protocol.ControlKeyRightArrow:
		return "Right"
	case protocol.ControlKeyShift:
		return "Shift_L"
	case protocol.ControlKeyRShift:
		return "Shift_R"
	case protocol.ControlKeySpace:
		return "space"
	case protocol.ControlKeyTab:
		return "Tab"
	case protocol.ControlKeyUpArrow:
		return "Up"
	case protocol.ControlKeyInsert:
		return "Insert"
	default:
		return ""
	}
}
