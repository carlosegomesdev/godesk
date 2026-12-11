//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

func openAppWindow(url string, softwareGPU bool) {
	candidates := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	}
	home, _ := os.UserHomeDir()
	profileDir := filepath.Join(home, "Library", "Application Support", "GoDesk", "app-profile")
	_ = os.MkdirAll(profileDir, 0o755)

	args := []string{
		"--app=" + url,
		"--window-size=1260,800",
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-infobars",
		"--disable-sync",
		"--disable-notifications",
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
		"--disable-features=Translate,AutofillServerCommunication",
	}
	if softwareGPU {
		args = append(args,
			"--disable-gpu",
			"--disable-gpu-compositing",
			"--disable-accelerated-2d-canvas",
			"--disable-accelerated-video-decode",
		)
	}

	for _, bin := range candidates {
		if _, err := os.Stat(bin); err == nil {
			if err := exec.Command(bin, args...).Start(); err == nil {
				return
			}
		}
	}
	_ = exec.Command("open", url).Start()
}
