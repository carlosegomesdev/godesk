//go:build windows

package clipboard

import (
	"errors"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

type windowsClipboard struct {
	mu sync.Mutex
}

func New() Provider {
	return &windowsClipboard{}
}

func (w *windowsClipboard) ReadText() (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		return "", err
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	ptr, _, err := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", err
	}
	defer procGlobalUnlock.Call(h)

	// Read null-terminated UTF-16 string safely (cap at 2M code units).
	const maxLen = 2 * 1024 * 1024
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), maxLen)
	n := 0
	for n < maxLen && u16[n] != 0 {
		n++
	}
	return string(utf16.Decode(u16[:n])), nil
}

func (w *windowsClipboard) WriteText(text string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		return err
	}
	defer procCloseClipboard.Call()

	_, _, _ = procEmptyClipboard.Call()

	encoded := utf16.Encode([]rune(text))
	encoded = append(encoded, 0)
	byteSize := uintptr(len(encoded) * 2)

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, byteSize)
	if hMem == 0 {
		return err
	}

	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return err
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(encoded))
	copy(dst, encoded)
	_, _, _ = procGlobalUnlock.Call(hMem)

	res, _, err := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		if err != nil {
			return err
		}
		return errors.New("clipboard: SetClipboardData failed")
	}
	return nil
}
