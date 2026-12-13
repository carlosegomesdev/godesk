package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"godesk/internal/rendezvous"
)

// Overridden at build time via:
// -ldflags "-X godesk/internal/updater.Version=v0.3.2 -X godesk/internal/updater.Repo=carlosegomesdev/godesk"
var (
	Version = "v0.3.2"
	Repo    = "carlosegomesdev/godesk"
)

// 12/12/2026 Carlos Batista - modo Amet: o build do AmetDesk nao se atualiza pelas releases publicas
// do GoDesk (a versao publica nao exige a ficha do Amet e reabriria o acesso direto). Para atualizar
// o AmetDesk, publique as releases dele em outro repositorio (-Repo no build-release.ps1).
const repoPublicoGoDesk = "carlosegomesdev/godesk"

// ErrAtualizacaoBloqueada: build em modo Amet apontando para as releases publicas do GoDesk.
var ErrAtualizacaoBloqueada = errors.New("atualizacao automatica desativada no AmetDesk (releases publicas do GoDesk)")

func atualizacaoBloqueada() bool {
	return rendezvous.SoAmet() && Repo == repoPublicoGoDesk
}

// CheckResult describes the latest release status on GitHub.
type CheckResult struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseNotes    string `json:"releaseNotes"`
	ReleaseURL      string `json:"releaseUrl"`
	AssetName       string `json:"assetName"`
	DownloadURL     string `json:"downloadUrl"`
	ChecksumsURL    string `json:"checksumsUrl,omitempty"`
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CleanupOldBinary removes leftover temporary files from a previous self-update.
func CleanupOldBinary() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		exe = resolved
	}
	_ = os.Remove(exe + ".old")
	_ = os.Remove(exe + ".new")
	if matches, err := filepath.Glob(exe + ".old.*"); err == nil {
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}
}

// Check queries GitHub Releases API for the latest published GoDesk release.
func Check(ctx context.Context) (*CheckResult, error) {
	if atualizacaoBloqueada() {
		return nil, ErrAtualizacaoBloqueada
	}
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "GoDesk-Updater/"+Version)

	cli := &http.Client{Timeout: 15 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return &CheckResult{
			CurrentVersion:  Version,
			LatestVersion:   Version,
			UpdateAvailable: false,
		}, nil
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("limite de consultas do GitHub atingido; tente novamente em alguns minutos")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github api status %d", resp.StatusCode)
	}

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}

	wantAssets := desiredAssetNames(runtime.GOOS, runtime.GOARCH)

	res := &CheckResult{
		CurrentVersion:  Version,
		LatestVersion:   rel.TagName,
		UpdateAvailable: CompareSemver(rel.TagName, Version) > 0,
		ReleaseNotes:    rel.Body,
		ReleaseURL:      rel.HTMLURL,
	}
	for _, want := range wantAssets {
		for _, a := range rel.Assets {
			if strings.EqualFold(a.Name, want) {
				res.AssetName = a.Name
				res.DownloadURL = a.BrowserDownloadURL
				break
			}
		}
		if res.DownloadURL != "" {
			break
		}
	}
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "SHA256SUMS.txt") {
			res.ChecksumsURL = a.BrowserDownloadURL
		}
	}
	return res, nil
}

// Apply downloads the latest binary, verifies SHA-256 (if published), atomically replaces
// the running executable, and starts the updated version.
func Apply(ctx context.Context, info *CheckResult) error {
	if atualizacaoBloqueada() {
		return ErrAtualizacaoBloqueada
	}
	if info == nil || info.DownloadURL == "" {
		return errors.New("nenhum binário de atualização disponível nesta release")
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolver executável atual: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != "" {
		exePath = resolved
	}

	newPath := exePath + ".new"
	oldPath := exePath + ".old"

	// Download new binary.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.DownloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "GoDesk-Updater/"+Version)
	cli := &http.Client{Timeout: 120 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("baixar atualização: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("falha no download (HTTP %d)", resp.StatusCode)
	}

	f, err := os.OpenFile(newPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		if os.IsPermission(err) {
			return errors.New("sem permissão de escrita na pasta do GoDesk; execute o instalador ou mova o aplicativo para uma pasta do usuário")
		}
		return fmt.Errorf("criar arquivo temporário: %w", err)
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(f, hasher), resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("gravar atualização: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(newPath)
		return closeErr
	}
	actualHash := hex.EncodeToString(hasher.Sum(nil))

	// Verify checksum against SHA256SUMS.txt when present in the release.
	if info.ChecksumsURL != "" {
		expected, err := fetchExpectedSHA256(ctx, info.ChecksumsURL, info.AssetName)
		if err == nil && expected != "" && !strings.EqualFold(expected, actualHash) {
			_ = os.Remove(newPath)
			return fmt.Errorf("falha na verificação SHA-256 (esperado %s, recebido %s)", expected, actualHash)
		}
	}

	// Swap binaries safely (with fallback backup name and retry for transient Windows AV locks).
	if err := os.Remove(oldPath); err != nil && !os.IsNotExist(err) {
		oldPath = fmt.Sprintf("%s.old.%d", exePath, time.Now().UnixNano())
	}
	if err := renameWithRetry(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("substituir executável atual: %w", err)
	}
	if err := renameWithRetry(newPath, exePath); err != nil {
		_ = renameWithRetry(oldPath, exePath)
		_ = os.Remove(newPath)
		return fmt.Errorf("ativar novo executável: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(exePath, 0o755)
	}

	// Spawn the updated binary with --after-update so it waits for the old instance to release ports.
	args := make([]string, 0, len(os.Args))
	hasFlag := false
	for _, a := range os.Args[1:] {
		if a == "--after-update" {
			hasFlag = true
		}
		args = append(args, a)
	}
	if !hasFlag {
		args = append(args, "--after-update")
	}
	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("restart updated GoDesk: %w", err)
	}
	return nil
}

func desiredAssetNames(goos, goarch string) []string {
	switch goos {
	case "windows":
		if goarch == "386" {
			return []string{"GoDesk-windows-x86.exe"}
		}
		return []string{"GoDesk-windows-x64.exe", "GoDesk.exe"}
	case "darwin":
		return []string{"godesk-macos-" + goarch}
	default:
		return []string{"godesk-" + goos + "-" + goarch}
	}
}

func renameWithRetry(src, dst string) error {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		if err := os.Rename(src, dst); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return lastErr
}

func fetchExpectedSHA256(ctx context.Context, url, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "GoDesk-Updater/"+Version)
	cli := &http.Client{Timeout: 15 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksums status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	return matchSHA256(string(raw), assetName), nil
}

func matchSHA256(content, assetName string) string {
	clean := strings.TrimPrefix(content, "\xef\xbb\xbf")
	for _, line := range strings.Split(clean, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.EqualFold(strings.TrimPrefix(fields[1], "*"), assetName) {
			return fields[0]
		}
	}
	return ""
}

// CompareSemver compares two semantic versions ("v0.2.1" vs "0.2.0").
// Returns 1 if a > b, -1 if a < b, 0 if equal.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemver(s string) [3]int {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V"))
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}
