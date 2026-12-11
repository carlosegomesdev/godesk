package capture

import "testing"

func TestIsAllZeroRGB(t *testing.T) {
	zero := make([]byte, 1920*1080*4)
	// Alpha channel alone (0xFF) must still count as all-black RGB.
	for i := 3; i < len(zero); i += 4 {
		zero[i] = 0xFF
	}
	if !IsAllZeroRGB(zero) {
		t.Fatalf("expected all-zero RGB buffer to be detected as blank")
	}

	// Non-zero center pixel must be detected as non-blank.
	mid := (len(zero) / 8) * 4
	zero[mid+1] = 42
	if IsAllZeroRGB(zero) {
		t.Fatalf("expected buffer with non-zero center pixel to not be blank")
	}
}
