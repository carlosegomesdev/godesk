//go:build darwin

package clipboard

import (
	"os/exec"
	"strings"
)

type darwinClipboard struct{}

func New() Provider {
	return &darwinClipboard{}
}

func (d *darwinClipboard) ReadText() (string, error) {
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (d *darwinClipboard) WriteText(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}
