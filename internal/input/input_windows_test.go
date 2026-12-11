//go:build windows

package input

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsInputStructSize(t *testing.T) {
	want := uintptr(40)
	if runtime.GOARCH == "386" || runtime.GOARCH == "arm" {
		want = 28
	}
	if got := unsafe.Sizeof(winMouseInputEvent{}); got != want {
		t.Fatalf("winMouseInputEvent size = %d, want %d for %s", got, want, runtime.GOARCH)
	}
	if got := unsafe.Sizeof(winKeybdInputEvent{}); got != want {
		t.Fatalf("winKeybdInputEvent size = %d, want %d for %s", got, want, runtime.GOARCH)
	}
}
