//go:build !windows && !darwin && !linux

package capture

import (
	"image"
	"image/color"
	"time"
)

// FallbackCapturer provides a cross-platform test pattern until X11/PipeWire/CoreGraphics
// backends are plugged in for non-Windows hosts.
type FallbackCapturer struct {
	width  int
	height int
}

func NewCapturer() (Capturer, error) {
	return &FallbackCapturer{width: 1280, height: 720}, nil
}

func (c *FallbackCapturer) Displays() []Display {
	return []Display{{
		Index:   0,
		Name:    "VIRTUAL0",
		X:       0,
		Y:       0,
		Width:   c.width,
		Height:  c.height,
		Primary: true,
		Scale:   1.0,
	}}
}

func (c *FallbackCapturer) CaptureRGBA(displayIdx int) (*image.RGBA, error) {
	img := image.NewRGBA(image.Rect(0, 0, c.width, c.height))
	shift := int(time.Now().UnixMilli()/50) % 255
	for y := 0; y < c.height; y++ {
		for x := 0; x < c.width; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*255/c.width + shift) % 256),
				G: uint8((y * 255 / c.height) % 256),
				B: 96,
				A: 255,
			})
		}
	}
	return img, nil
}

func (c *FallbackCapturer) Close() error { return nil }
