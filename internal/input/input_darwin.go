//go:build darwin

package input

import (
	"fmt"
	"os/exec"
	"strings"

	"godesk/internal/protocol"
)

// DarwinInjector uses cliclick (when installed) and macOS osascript for zero-CGO input injection.
type DarwinInjector struct {
	hasCliclick bool
}

func NewInjector() Injector {
	_, err := exec.LookPath("cliclick")
	return &DarwinInjector{hasCliclick: err == nil}
}

func (d *DarwinInjector) HandleMouse(ev *protocol.MouseEvent) error {
	if ev == nil || !d.hasCliclick {
		return nil
	}
	evType := ev.Mask & protocol.MouseTypeMask
	buttons := ev.Mask >> 3
	coord := fmt.Sprintf("%d,%d", ev.X, ev.Y)

	switch evType {
	case protocol.MouseTypeMove:
		return exec.Command("cliclick", "m:"+coord).Run()
	case protocol.MouseTypeDown:
		if buttons == protocol.MouseButtonRight {
			return exec.Command("cliclick", "rc:"+coord).Run()
		}
		return exec.Command("cliclick", "dd:"+coord).Run()
	case protocol.MouseTypeUp:
		if buttons != protocol.MouseButtonRight {
			return exec.Command("cliclick", "du:"+coord).Run()
		}
	}
	return nil
}

func (d *DarwinInjector) HandleKey(ev *protocol.KeyEvent) error {
	if ev == nil {
		return nil
	}
	if ev.Seq != "" {
		return osascriptType(ev.Seq)
	}
	if ev.HasUnicode && ev.Unicode != 0 && (ev.Down || ev.Press) {
		return osascriptType(string(rune(ev.Unicode)))
	}
	if (ev.HasControl || ev.ControlKey != protocol.ControlKeyUnknown) && (ev.Down || ev.Press) {
		if code, ok := controlKeyToMacCode(ev.ControlKey); ok {
			return exec.Command("osascript", "-e", fmt.Sprintf(`tell application "System Events" to key code %d`, code)).Run()
		}
	}
	return nil
}

func osascriptType(s string) error {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return exec.Command("osascript", "-e", fmt.Sprintf(`tell application "System Events" to keystroke "%s"`, escaped)).Run()
}

func controlKeyToMacCode(k protocol.ControlKey) (int, bool) {
	switch k {
	case protocol.ControlKeyReturn, protocol.ControlKeyNumpadEnt:
		return 36, true
	case protocol.ControlKeyTab:
		return 48, true
	case protocol.ControlKeySpace:
		return 49, true
	case protocol.ControlKeyBackspace:
		return 51, true
	case protocol.ControlKeyEscape:
		return 53, true
	case protocol.ControlKeyDelete:
		return 117, true
	case protocol.ControlKeyLeftArrow:
		return 123, true
	case protocol.ControlKeyRightArrow:
		return 124, true
	case protocol.ControlKeyDownArrow:
		return 125, true
	case protocol.ControlKeyUpArrow:
		return 126, true
	case protocol.ControlKeyHome:
		return 115, true
	case protocol.ControlKeyEnd:
		return 119, true
	case protocol.ControlKeyPageUp:
		return 116, true
	case protocol.ControlKeyPageDown:
		return 121, true
	default:
		return 0, false
	}
}
