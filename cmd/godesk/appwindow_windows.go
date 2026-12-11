//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// openAppWindow launches GoDesk as a clean standalone desktop app window without
// browser toolbars, infobars, translate banners, sidebars, or crash-restore bubbles.
func openAppWindow(url string, softwareGPU bool) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
	}

	profileDir := filepath.Join(os.Getenv("LOCALAPPDATA"), "GoDesk", "app-profile")
	_ = os.MkdirAll(profileDir, 0o755)
	// Clean any stale crash-exit flags in profile so Edge/Chrome never shows "Restore pages?".
	_ = os.Remove(filepath.Join(profileDir, "Default", "Sessions"))

	args := []string{
		"--app=" + url,
		"--window-size=1260,800",
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-infobars",
		"--disable-sync",
		"--disable-notifications",
		"--disable-component-update",
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
		"--suppress-message-center-popups",
		"--disable-features=Translate,msEdgeSidebarV2,EdgeCollections,msEdgeMiniMenu,AutofillServerCommunication,InterestFeedContentSuggestions",
		"--app-auto-launched",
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
		if bin == "" {
			continue
		}
		if _, err := os.Stat(bin); err == nil {
			cmd := exec.Command(bin, args...)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
			if err := cmd.Start(); err == nil {
				return
			}
		}
	}

	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
