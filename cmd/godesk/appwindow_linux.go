//go:build linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

func openAppWindow(url string, softwareGPU bool) {
	candidates := []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"microsoft-edge",
		"brave-browser",
	}
	cfgBase, err := os.UserConfigDir()
	if err != nil {
		cfgBase = os.TempDir()
	}
	profileDir := filepath.Join(cfgBase, "godesk", "app-profile")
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
		"--class=GoDesk",
	}
	if softwareGPU {
		args = append(args,
			"--disable-gpu",
			"--disable-gpu-compositing",
			"--disable-accelerated-2d-canvas",
			"--disable-accelerated-video-decode",
		)
	}

	for _, name := range candidates {
		if bin, err := exec.LookPath(name); err == nil {
			if err := exec.Command(bin, args...).Start(); err == nil {
				return
			}
		}
	}
	_ = exec.Command("xdg-open", url).Start()
}
