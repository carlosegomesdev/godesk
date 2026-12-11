//go:build windows

package capture

import (
	"testing"
	"unsafe"
)

func TestBitmapInfoHeaderSize(t *testing.T) {
	if got := unsafe.Sizeof(bitmapInfoHeader{}); got != 40 {
		t.Fatalf("bitmapInfoHeader size = %d, want 40", got)
	}
}

func TestWindowsGDICapturerPrimaryAndFallback(t *testing.T) {
	capImpl, err := NewCapturer()
	if err != nil {
		t.Fatalf("NewCapturer failed: %v", err)
	}
	defer capImpl.Close()

	winCap, ok := capImpl.(*WindowsGDICapturer)
	if !ok {
		t.Fatalf("expected *WindowsGDICapturer, got %T", capImpl)
	}

	displays := winCap.Displays()
	if len(displays) == 0 {
		t.Fatal("expected at least one display")
	}

	img, err := winCap.CaptureRGBA(0)
	if err != nil {
		t.Skipf("interactive desktop unavailable in this session: %v", err)
	}
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatalf("invalid captured dimensions: %v", img.Bounds())
	}
	if !winCap.preferGetDIBits && (winCap.dibBmp == 0 || winCap.dibBits == nil) {
		t.Fatal("expected CreateDIBSection primary path to be active")
	}

	// Verify second frame reuses the cached DIB section cleanly.
	img2, err := winCap.CaptureRGBA(0)
	if err != nil {
		t.Fatalf("second CaptureRGBA failed: %v", err)
	}
	if img2.Bounds() != img.Bounds() {
		t.Fatalf("second frame bounds = %v, want %v", img2.Bounds(), img.Bounds())
	}

	// Verify unselected GetDIBits fallback path works cleanly too.
	winCap.mu.Lock()
	d := winCap.displays[0]
	screenDC, srcX, srcY, releaseDC, err := openDisplayDC(d)
	if err != nil {
		winCap.mu.Unlock()
		t.Fatalf("openDisplayDC failed: %v", err)
	}
	bgra, _, fbErr := winCap.captureViaGetDIBitsLocked(screenDC, srcX, srcY, d, true)
	releaseDC()
	winCap.mu.Unlock()
	if fbErr != nil {
		t.Fatalf("captureViaGetDIBitsLocked failed: %v", fbErr)
	}
	if len(bgra) != d.Width*d.Height*4 {
		t.Fatalf("fallback buffer len = %d, want %d", len(bgra), d.Width*d.Height*4)
	}
}
