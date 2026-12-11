//go:build windows && (amd64 || arm64)

package input

// Win32 INPUT structs matching 64-bit Windows ABI (40 bytes total).
type winMouseInputEvent struct {
	typ uint32
	_   uint32 // 4-byte alignment padding before 8-byte aligned MOUSEINPUT union
	mi  mouseInput
}

type winKeybdInputEvent struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte // pad KEYBDINPUT (24B) to MOUSEINPUT (32B)
}
