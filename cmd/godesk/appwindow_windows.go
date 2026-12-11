//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// openAppWindow opens GoDesk as a standalone desktop app window (no address bar/tabs)
// using Edge or Chrome app mode, falling back to the default browser.
func openAppWindow(url string) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
	}

	profileDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "GoDesk", "app-profile")
	_ = os.MkdirAll(profileDir, 0o755)

	for _, bin := range candidates {
		if bin == "" {
			continue
		}
		if _, err := os.Stat(bin); err == nil {
			cmd := exec.Command(
				bin,
				"--app="+url,
				"--window-size=1260,800",
				"--user-data-dir="+profileDir,
				"--no-first-run",
				"--no-default-browser-check",
			)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
			if err := cmd.Start(); err == nil {
				return
			}
		}
	}

	// Fallback: open in default system browser.
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
