//go:build windows && (386 || arm)

package input

// Win32 INPUT structs matching 32-bit Windows ABI (28 bytes total).
type winMouseInputEvent struct {
	typ uint32
	mi  mouseInput
}

type winKeybdInputEvent struct {
	typ uint32
	ki  keybdInput
	_   [8]byte // pad KEYBDINPUT (16B) to MOUSEINPUT (24B)
}
