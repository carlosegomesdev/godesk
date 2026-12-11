package capture

import (
	"bytes"
	"image"
	"image/jpeg"

	"godesk/internal/protocol"
)

// Display describes a physical or virtual monitor.
type Display struct {
	Index   int
	Name    string
	X       int
	Y       int
	Width   int
	Height  int
	Primary bool
	Scale   float64
}

func (d Display) ToProto() *protocol.DisplayInfo {
	scale := d.Scale
	if scale <= 0 {
		scale = 1.0
	}
	return &protocol.DisplayInfo{
		X:              int32(d.X),
		Y:              int32(d.Y),
		Width:          int32(d.Width),
		Height:         int32(d.Height),
		Name:           d.Name,
		Online:         true,
		CursorEmbedded: true,
		Scale:          scale,
	}
}

// Capturer abstracts OS screen capture (Windows GDI/DXGI, Linux X11/PipeWire, macOS CoreGraphics).
type Capturer interface {
	Displays() []Display
	CaptureRGBA(displayIdx int) (*image.RGBA, error)
	Close() error
}

// EncodeJPEG encodes an RGBA frame to JPEG using pure Go image/jpeg.
func EncodeJPEG(img *image.RGBA, quality int) ([]byte, error) {
	if quality <= 0 || quality > 100 {
		quality = 65
	}
	var buf bytes.Buffer
	buf.Grow(len(img.Pix) / 16)
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SampledHash computes a fast FNV-1a hash over strided pixels to skip identical frames.
func SampledHash(img *image.RGBA) uint64 {
	const (
		offset64 uint64 = 14695981039346656037
		prime64  uint64 = 1099511628211
	)
	h := offset64
	pix := img.Pix
	// Stride by 32 bytes (8 pixels) for sub-millisecond change detection on 1080p/4K screens.
	for i := 0; i < len(pix); i += 32 {
		h ^= uint64(pix[i])
		h *= prime64
		if i+2 < len(pix) {
			h ^= uint64(pix[i+1])<<8 | uint64(pix[i+2])<<16
			h *= prime64
		}
	}
	return h
}

// IsAllZeroRGB performs a fast strided sample over a 32-bit BGRA/RGBA pixel buffer
// to detect completely blank/black captures returned by faulty display drivers.
func IsAllZeroRGB(buf []byte) bool {
	if len(buf) < 4 {
		return true
	}
	pixels := len(buf) / 4
	step := pixels / 256
	if step < 1 {
		step = 1
	}
	stride := step * 4
	for i := 0; i+2 < len(buf); i += stride {
		if (buf[i] | buf[i+1] | buf[i+2]) != 0 {
			return false
		}
	}
	// Also sample the center pixel in case a small UI window is centered on a dark desktop.
	mid := (pixels / 2) * 4
	if mid+2 < len(buf) && (buf[mid]|buf[mid+1]|buf[mid+2]) != 0 {
		return false
	}
	return true
}
