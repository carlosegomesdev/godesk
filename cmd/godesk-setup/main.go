//go:build windows

package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Injected via -ldflags "-X main.AppVersion=v0.3.1"
var AppVersion = "v0.3.1"

var (
	user32         = syscall.NewLazyDLL("user32.dll")
	procMessageBox = user32.NewProc("MessageBoxW")
)

const (
	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbIconError       = 0x00000010
	mbIconQuestion    = 0x00000020
	mbIconInformation = 0x00000040
	idYes             = 6
)

func msgBox(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	ret, _, _ := procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
	return int(ret)
}

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "GoDesk")
}

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func stopRunningGoDesk() {
	cli := &http.Client{Timeout: 600 * time.Millisecond}
	if resp, err := cli.Post("http://127.0.0.1:8080/api/shutdown", "application/json", nil); err == nil {
		_ = resp.Body.Close()
		time.Sleep(500 * time.Millisecond)
	}
	_ = runHidden("taskkill", "/F", "/IM", "GoDesk.exe")
	_ = runHidden("taskkill", "/F", "/IM", "godesk.exe")
	time.Sleep(350 * time.Millisecond)
}

func createShortcut(lnkPath, targetPath, workDir, desc string) error {
	if err := os.MkdirAll(filepath.Dir(lnkPath), 0o755); err != nil {
		return err
	}
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	ps := fmt.Sprintf(
		"$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut('%s'); $s.TargetPath = '%s'; $s.WorkingDirectory = '%s'; $s.IconLocation = '%s,0'; $s.Description = '%s'; $s.Save()",
		esc(lnkPath), esc(targetPath), esc(workDir), esc(targetPath), esc(desc),
	)
	return runHidden("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
}

func registerUninstall(dir, exePath, uninstPath string) {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\GoDesk`
	_ = runHidden("reg", "add", key, "/v", "DisplayName", "/t", "REG_SZ", "/d", "GoDesk Remote Desktop", "/f")
	_ = runHidden("reg", "add", key, "/v", "DisplayVersion", "/t", "REG_SZ", "/d", AppVersion, "/f")
	_ = runHidden("reg", "add", key, "/v", "Publisher", "/t", "REG_SZ", "/d", "Carlos Batista", "/f")
	_ = runHidden("reg", "add", key, "/v", "InstallLocation", "/t", "REG_SZ", "/d", dir, "/f")
	_ = runHidden("reg", "add", key, "/v", "DisplayIcon", "/t", "REG_SZ", "/d", exePath, "/f")
	_ = runHidden("reg", "add", key, "/v", "UninstallString", "/t", "REG_SZ", "/d", fmt.Sprintf(`"%s" --uninstall`, uninstPath), "/f")
	_ = runHidden("reg", "add", key, "/v", "NoModify", "/t", "REG_DWORD", "/d", "1", "/f")
	_ = runHidden("reg", "add", key, "/v", "NoRepair", "/t", "REG_DWORD", "/d", "1", "/f")
}

func setAutostart(exePath string, enable bool) {
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	if enable {
		_ = runHidden("reg", "add", key, "/v", "GoDesk", "/t", "REG_SZ", "/d", fmt.Sprintf(`"%s" --no-window`, exePath), "/f")
	} else {
		_ = runHidden("reg", "delete", key, "/v", "GoDesk", "/f")
	}
}

func doUninstall(silent bool) {
	if !silent {
		ans := msgBox("Desinstalar GoDesk", "Deseja remover o GoDesk e seus atalhos deste computador?", mbYesNo|mbIconQuestion)
		if ans != idYes {
			return
		}
	}
	stopRunningGoDesk()

	home, _ := os.UserHomeDir()
	_ = os.Remove(filepath.Join(home, "Desktop", "GoDesk.lnk"))
	appData := os.Getenv("APPDATA")
	if appData != "" {
		_ = os.RemoveAll(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "GoDesk"))
	}
	_ = runHidden("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\GoDesk`, "/f")
	setAutostart("", false)

	dir := installDir()
	_ = os.Remove(filepath.Join(dir, "GoDesk.exe"))
	_ = os.Remove(filepath.Join(dir, "GoDesk.exe.old"))

	if !silent {
		msgBox("GoDesk", "GoDesk desinstalado com sucesso!\n(Seu arquivo godesk.json em "+dir+" foi preservado caso reinstale depois.)", mbOK|mbIconInformation)
	}
}

func main() {
	uninstall := flag.Bool("uninstall", false, "Uninstall GoDesk")
	silent := flag.Bool("S", false, "Silent install/uninstall without dialogs")
	autostart := flag.Bool("autostart", false, "Start GoDesk automatically with Windows")
	noLaunch := flag.Bool("no-launch", false, "Do not launch GoDesk after install")
	flag.Parse()

	if *uninstall {
		doUninstall(*silent)
		return
	}

	if len(embeddedGoDeskExe) == 0 {
		msgBox("Erro no Instalador", "Este binário foi compilado sem o payload GoDesk.exe (-tags setuppayload).", mbOK|mbIconError)
		os.Exit(1)
	}

	dir := installDir()
	exePath := filepath.Join(dir, "GoDesk.exe")
	uninstPath := filepath.Join(dir, "Uninstall.exe")

	if !*silent {
		ans := msgBox(
			fmt.Sprintf("Instalador GoDesk %s", AppVersion),
			fmt.Sprintf("Deseja instalar o GoDesk %s?\n\nDestino: %s\n\n• Cria atalhos na Área de Trabalho e Menu Iniciar\n• Preserva seu ID e senha fixa se já instalados\n• Atualização automática via GitHub Releases", AppVersion, dir),
			mbYesNo|mbIconQuestion,
		)
		if ans != idYes {
			return
		}
	}

	stopRunningGoDesk()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		msgBox("Erro na Instalação", fmt.Sprintf("Não foi possível criar a pasta %s:\n%v", dir, err), mbOK|mbIconError)
		os.Exit(1)
	}

	if err := os.WriteFile(exePath, embeddedGoDeskExe, 0o755); err != nil {
		msgBox("Erro na Instalação", fmt.Sprintf("Não foi possível gravar GoDesk.exe:\n%v", err), mbOK|mbIconError)
		os.Exit(1)
	}

	// Copy installer itself as Uninstall.exe for Windows Add/Remove Programs.
	if selfPath, err := os.Executable(); err == nil && !strings.EqualFold(selfPath, uninstPath) {
		if selfBytes, err := os.ReadFile(selfPath); err == nil {
			_ = os.WriteFile(uninstPath, selfBytes, 0o755)
		}
	}

	home, _ := os.UserHomeDir()
	_ = createShortcut(filepath.Join(home, "Desktop", "GoDesk.lnk"), exePath, dir, "GoDesk Remote Desktop")
	if appData := os.Getenv("APPDATA"); appData != "" {
		startLnk := filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "GoDesk", "GoDesk.lnk")
		_ = createShortcut(startLnk, exePath, dir, "GoDesk Remote Desktop")
	}

	registerUninstall(dir, exePath, uninstPath)
	if *autostart {
		setAutostart(exePath, true)
	}

	if !*silent {
		msgBox(
			fmt.Sprintf("GoDesk %s Instalado", AppVersion),
			"GoDesk instalado com sucesso!\n\nAtalhos criados na Área de Trabalho e no Menu Iniciar.\nO aplicativo será aberto agora.",
			mbOK|mbIconInformation,
		)
	}

	if !*noLaunch {
		cmd := exec.Command(exePath)
		cmd.Dir = dir
		_ = cmd.Start()
	}
}
