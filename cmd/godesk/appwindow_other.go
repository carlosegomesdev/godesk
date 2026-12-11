//go:build !windows && !darwin && !linux

package main

import (
	"os/exec"
	"runtime"
)

func openAppWindow(url string, _ bool) {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
