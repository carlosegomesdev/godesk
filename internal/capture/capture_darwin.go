//go:build darwin

package capture

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
)

// DarwinCapturer captures the macOS desktop using the built-in `screencapture` tool (zero CGO).
type DarwinCapturer struct {
	mu       sync.Mutex
	displays []Display
	tmpFile  string
}

func NewCapturer() (Capturer, error) {
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("godesk-cap-%d.jpg", os.Getpid()))
	c := &DarwinCapturer{tmpFile: tmp}
	c.refreshDisplays()
	return c, nil
}

func (c *DarwinCapturer) refreshDisplays() {
	out, err := exec.Command("system_profiler", "SPDisplaysDataType").Output()
	var found []Display
	if err == nil {
		re := regexp.MustCompile(`Resolution:\s*(\d+)\s*x\s*(\d+)`)
		matches := re.FindAllStringSubmatch(string(out), -1)
		for i, m := range matches {
			w, _ := strconv.Atoi(m[1])
			h, _ := strconv.Atoi(m[2])
			if w > 0 && h > 0 {
				found = append(found, Display{
					Index:   i,
					Name:    fmt.Sprintf("DISPLAY%d", i+1),
					Width:   w,
					Height:  h,
					Primary: i == 0,
					Scale:   1.0,
				})
			}
		}
	}
	if len(found) == 0 {
		found = []Display{{
			Index:   0,
			Name:    "DISPLAY1",
			Width:   1440,
			Height:  900,
			Primary: true,
			Scale:   1.0,
		}}
	}
	c.displays = found
}

func (c *DarwinCapturer) Displays() []Display {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Display, len(c.displays))
	copy(out, c.displays)
	return out
}

func (c *DarwinCapturer) CaptureRGBA(displayIdx int) (*image.RGBA, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	dispArg := strconv.Itoa(displayIdx + 1)
	cmd := exec.Command("screencapture", "-x", "-C", "-t", "jpg", "-D", dispArg, c.tmpFile)
	if err := cmd.Run(); err != nil {
		// Retry without -D for single-display Macs.
		if err2 := exec.Command("screencapture", "-x", "-C", "-t", "jpg", c.tmpFile).Run(); err2 != nil {
			return nil, fmt.Errorf("darwin capture: %w", err2)
		}
	}

	raw, err := os.ReadFile(c.tmpFile)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba, nil
}

func (c *DarwinCapturer) Close() error {
	_ = os.Remove(c.tmpFile)
	return nil
}
