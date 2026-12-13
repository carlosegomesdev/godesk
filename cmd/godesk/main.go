package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"godesk/internal/crypto"
	"godesk/internal/host"
	"godesk/internal/lan"
	"godesk/internal/rendezvous"
	"godesk/internal/updater"
	"godesk/internal/web"
)

type persistedConfig struct {
	ID               string           `json:"id"`
	UUID             string           `json:"uuid"`
	PrivateKey       string           `json:"private_key"`
	Password         string           `json:"password"`
	FixedPassword    string           `json:"fixed_password,omitempty"`
	PasswordMode     string           `json:"password_mode,omitempty"`
	Theme            string            `json:"theme,omitempty"`
	FPS              int               `json:"fps,omitempty"`
	JPEGQuality      int               `json:"jpeg_quality,omitempty"`
	SoftwareVideo    bool              `json:"software_video,omitempty"`
	SecureDirect     *bool             `json:"secure_direct,omitempty"`
	Permissions      *host.Permissions `json:"permissions,omitempty"`
	RendezvousServer string           `json:"rendezvous_server,omitempty"`
	RelayServer      string           `json:"relay_server,omitempty"`
	ServerPublicKey  string           `json:"server_public_key,omitempty"`
	Recents          []web.RecentPeer `json:"recents,omitempty"`
}

type configStore struct {
	mu   sync.Mutex
	path string
	cfg  *persistedConfig
}

func (s *configStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, raw, 0o600)
}

func (s *configStore) GetSettings() web.AppSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	theme := s.cfg.Theme
	if theme == "" {
		theme = "dark"
	}
	fps := s.cfg.FPS
	if fps <= 0 {
		fps = 20
	}
	q := s.cfg.JPEGQuality
	if q <= 0 {
		q = 65
	}
	sec := true
	if s.cfg.SecureDirect != nil {
		sec = *s.cfg.SecureDirect
	}
	perms := host.DefaultPermissions()
	if s.cfg.Permissions != nil {
		perms = *s.cfg.Permissions
	}
	return web.AppSettings{
		Theme:            theme,
		FPS:              fps,
		JPEGQuality:      q,
		SoftwareVideo:    s.cfg.SoftwareVideo,
		SecureDirect:     sec,
		Permissions:      perms,
		RendezvousServer: s.cfg.RendezvousServer,
		RelayServer:      s.cfg.RelayServer,
		ServerPublicKey:  s.cfg.ServerPublicKey,
	}
}

func (s *configStore) SaveSettings(next web.AppSettings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Theme = next.Theme
	s.cfg.FPS = next.FPS
	s.cfg.JPEGQuality = next.JPEGQuality
	s.cfg.SoftwareVideo = next.SoftwareVideo
	sec := next.SecureDirect
	s.cfg.SecureDirect = &sec
	p := next.Permissions
	s.cfg.Permissions = &p
	s.cfg.RendezvousServer = next.RendezvousServer
	s.cfg.RelayServer = next.RelayServer
	s.cfg.ServerPublicKey = next.ServerPublicKey
	return s.saveLocked()
}

func (s *configStore) GetRecents() []web.RecentPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]web.RecentPeer, len(s.cfg.Recents))
	copy(out, s.cfg.Recents)
	return out
}

func (s *configStore) UpsertRecent(p web.RecentPeer) []web.RecentPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i, existing := range s.cfg.Recents {
		if existing.Target == p.Target {
			p.Favorite = existing.Favorite || p.Favorite
			if p.Alias == "" {
				p.Alias = existing.Alias
			}
			if p.Password == "" {
				p.Password = existing.Password
			}
			// Move to front.
			s.cfg.Recents = append(s.cfg.Recents[:i], s.cfg.Recents[i+1:]...)
			s.cfg.Recents = append([]web.RecentPeer{p}, s.cfg.Recents...)
			found = true
			break
		}
	}
	if !found {
		s.cfg.Recents = append([]web.RecentPeer{p}, s.cfg.Recents...)
	}
	if len(s.cfg.Recents) > 50 {
		s.cfg.Recents = s.cfg.Recents[:50]
	}
	_ = s.saveLocked()
	out := make([]web.RecentPeer, len(s.cfg.Recents))
	copy(out, s.cfg.Recents)
	return out
}

func (s *configStore) ToggleFavorite(target string) []web.RecentPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Recents {
		if s.cfg.Recents[i].Target == target {
			s.cfg.Recents[i].Favorite = !s.cfg.Recents[i].Favorite
			break
		}
	}
	_ = s.saveLocked()
	out := make([]web.RecentPeer, len(s.cfg.Recents))
	copy(out, s.cfg.Recents)
	return out
}

func (s *configStore) DeleteRecent(target string) []web.RecentPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Recents {
		if s.cfg.Recents[i].Target == target {
			s.cfg.Recents = append(s.cfg.Recents[:i], s.cfg.Recents[i+1:]...)
			break
		}
	}
	_ = s.saveLocked()
	out := make([]web.RecentPeer, len(s.cfg.Recents))
	copy(out, s.cfg.Recents)
	return out
}

func defaultConfigPath() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "godesk.json")
	}
	return "godesk.json"
}

func loadOrCreateConfig(path string) (*configStore, *crypto.Identity, error) {
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			var cfg persistedConfig
			if err := json.Unmarshal(raw, &cfg); err == nil && cfg.ID != "" && cfg.PrivateKey != "" {
				id, err := crypto.IdentityFromBase64(cfg.PrivateKey)
				if err == nil {
					if cfg.UUID == "" {
						cfg.UUID = crypto.GenerateUUIDv4()
					}
					if cfg.Password == "" {
						cfg.Password = crypto.RandomAlphaNum(8)
					}
					if cfg.PasswordMode == "" {
						cfg.PasswordMode = host.PasswordModeBoth
					}
					return &configStore{path: path, cfg: &cfg}, id, nil
				}
			}
		}
	}

	id, err := crypto.GenerateIdentity()
	if err != nil {
		return nil, nil, err
	}
	sec := true
	perms := host.DefaultPermissions()
	cfg := &persistedConfig{
		ID:           crypto.GeneratePeerID(),
		UUID:         crypto.GenerateUUIDv4(),
		PrivateKey:   id.PrivateKeyBase64(),
		Password:     crypto.RandomAlphaNum(8),
		PasswordMode: host.PasswordModeBoth,
		Theme:        "dark",
		FPS:          20,
		JPEGQuality:  65,
		SecureDirect: &sec,
		Permissions:  &perms,
	}
	store := &configStore{path: path, cfg: cfg}
	_ = store.saveLocked()
	return store, id, nil
}

// enderecoDireto: no modo Amet a escuta direta fica so em 127.0.0.1 (conexao ao proprio ID continua
// funcionando; da rede ninguem entra sem a ficha do Amet). Fora dele, o endereco pedido.
func enderecoDireto(pedido string) string {
	if !rendezvous.SoAmet() {
		return pedido
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(parsePort(pedido, rendezvous.PortDirect)))
}

func isAlreadyRunning(webURL string) bool {
	cli := &http.Client{Timeout: 300 * time.Millisecond}
	resp, err := cli.Get(webURL + "/api/status")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func waitForHTTPReady(webAddr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", webAddr, 150*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(60 * time.Millisecond)
	}
	return false
}

func parsePort(addr string, fallback int) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return fallback
	}
	v, err := strconv.Atoi(p)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func main() {
	var (
		mode          = flag.String("mode", "both", "Execution mode: both, host, or web")
		configPath    = flag.String("config", defaultConfigPath(), "Path to persistent identity/config JSON")
		peerID        = flag.String("id", "", "Override 9-digit GoDesk Peer ID")
		password      = flag.String("password", "", "Override temporary access password")
		fixedPassword = flag.String("fixed-password", "", "Set and persist a fixed (permanent) access password")
		passwordMode  = flag.String("password-mode", "", "Password mode: both, permanent, or temporary")
		directAddr    = flag.String("direct-addr", fmt.Sprintf(":%d", rendezvous.PortDirect), "Host direct TCP listen address")
		secureDirect  = flag.Bool("secure-direct", true, "Require NaCl encryption handshake on direct TCP connections")
		webAddr       = flag.String("web-addr", "127.0.0.1:8080", "Embedded App UI HTTP listen address")
		noWindow      = flag.Bool("no-window", false, "Do not automatically open the desktop app window")
		softwareGPU   = flag.Bool("software-gpu", false, "Disable GPU acceleration in desktop window (compatibility mode for older GPUs)")
		afterUpdate   = flag.Bool("after-update", false, "Internal flag: wait for previous instance to exit after self-update")
		rvServer      = flag.String("rendezvous", "", "Optional custom rendezvous server (host[:21116])")
		relayServer   = flag.String("relay", "", "Optional custom relay server (host[:21117])")
		serverKey     = flag.String("key", "", "Optional signaling server Ed25519 public key (base64)")
		licenceKey    = flag.String("licence-key", "", "Optional access key for signaling/relay server")
		fps           = flag.Int("fps", 0, "Override target host capture FPS")
		quality       = flag.Int("quality", 0, "Override JPEG frame quality (1-100)")
		// 12/12/2026 Carlos Batista - origens do Amet aceitas pela ponte AmetDesk (internal/web/amet.go).
		ametOrigins = flag.String("amet-origins", strings.Join(web.DefaultAmetOrigins, ","), "Comma-separated Amet origins allowed to use the AmetDesk bridge")
	)
	flag.Parse()

	updater.CleanupOldBinary()

	webURL := "http://" + *webAddr

	// After a self-update, wait briefly for the previous process to close ports.
	if *afterUpdate {
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) && isAlreadyRunning(webURL) {
			time.Sleep(150 * time.Millisecond)
		}
		updater.CleanupOldBinary()
	}

	// Single-instance behavior: if GoDesk is already running, just bring up the app window.
	if (*mode == "both" || *mode == "web") && isAlreadyRunning(webURL) {
		if !*noWindow {
			openAppWindow(webURL, *softwareGPU)
		}
		return
	}

	store, identity, err := loadOrCreateConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to initialize identity: %v", err)
	}

	// Track explicit flags so saved settings in godesk.json aren't overwritten unintentionally.
	flagSet := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { flagSet[f.Name] = true })

	store.mu.Lock()
	cfg := store.cfg
	dirty := false
	if *peerID != "" {
		cfg.ID = *peerID
		dirty = true
	}
	if *password != "" {
		cfg.Password = *password
		dirty = true
	}
	if *fixedPassword != "" {
		cfg.FixedPassword = *fixedPassword
		dirty = true
	}
	if *passwordMode != "" {
		cfg.PasswordMode = *passwordMode
		dirty = true
	}
	if flagSet["secure-direct"] {
		v := *secureDirect
		cfg.SecureDirect = &v
		dirty = true
	}
	if *rvServer != "" {
		cfg.RendezvousServer = *rvServer
		dirty = true
	}
	if *relayServer != "" {
		cfg.RelayServer = *relayServer
		dirty = true
	}
	if *serverKey != "" {
		cfg.ServerPublicKey = *serverKey
		dirty = true
	}
	if *fps > 0 {
		cfg.FPS = *fps
		dirty = true
	}
	if *quality > 0 {
		cfg.JPEGQuality = *quality
		dirty = true
	}
	if flagSet["software-gpu"] {
		cfg.SoftwareVideo = *softwareGPU
		dirty = true
	}
	if dirty {
		_ = store.saveLocked()
	}
	store.mu.Unlock()

	settings := store.GetSettings()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		hostSrv *host.Server
		webSrv  *web.Server
		lanSvc  *lan.Service
	)

	if *mode == "both" || *mode == "host" {
		rvAddr := settings.RendezvousServer
		rvPubKey := settings.ServerPublicKey
		// 12/12/2026 Carlos Batista - modo Amet (internal/rendezvous/amet.go): so o servidor do Amet
		// embutido no build; servidor trocado nas configuracoes nao vale.
		if rendezvous.SoAmet() {
			rvAddr, rvPubKey = "", ""
		}
		if rvAddr == "" {
			rvAddr = rendezvous.DefaultRendezvousServer
			if rvPubKey == "" {
				rvPubKey = rendezvous.DefaultServerPublicKey
			}
		}
		rvCfg := &rendezvous.Config{
			ID:               cfg.ID,
			UUID:             []byte(cfg.UUID),
			Identity:         identity,
			RendezvousServer: rvAddr,
			RelayServer:      settings.RelayServer,
			ServerPublicKey:  rvPubKey,
			LicenceKey:       *licenceKey,
		}

		perms := settings.Permissions
		hostCfg := host.Config{
			ID:            cfg.ID,
			Password:      cfg.Password,
			FixedPassword: cfg.FixedPassword,
			PasswordMode:  cfg.PasswordMode,
			Permissions:   &perms,
			DirectAddr:    enderecoDireto(*directAddr),
			SecureDirect:  settings.SecureDirect,
			Identity:      identity,
			Rendezvous:    rvCfg,
			FPS:           settings.FPS,
			JPEGQuality:   settings.JPEGQuality,
			OnChat: func(peerName, text string) {
				if webSrv != nil {
					webSrv.RecordHostChat(peerName, text)
				}
			},
			OnPasswordChange: func(ps host.PasswordSettings) error {
				store.mu.Lock()
				store.cfg.Password = ps.TemporaryPassword
				store.cfg.FixedPassword = ps.FixedPassword
				store.cfg.PasswordMode = ps.Mode
				err := store.saveLocked()
				store.mu.Unlock()
				return err
			},
		}

		hostSrv, err = host.NewServer(hostCfg)
		if err != nil {
			log.Fatalf("failed to create host server: %v", err)
		}
		// Modo Amet: sem anuncio na LAN (ninguem conecta sem passar pelo servidor do Amet).
		if !rendezvous.SoAmet() {
			lanSvc = lan.NewService(cfg.ID, parsePort(*directAddr, rendezvous.PortDirect))
		}
	}

	if *mode == "both" || *mode == "web" {
		webSrv = web.NewServer(*webAddr, hostSrv, lanSvc, store, stop)
		// Janela aberta pelo Amet: so quando ha interface (--no-window = modo headless, sem janela).
		var abrirJanelaAmet func(string)
		if !*noWindow {
			gpuSoftware := *softwareGPU || settings.SoftwareVideo
			abrirJanelaAmet = func(fragmento string) { openAppWindow(webURL+"/"+fragmento, gpuSoftware) }
		}
		webSrv.ConfigurarAmet(strings.Split(*ametOrigins, ","), abrirJanelaAmet)
	}

	fmt.Println("====================================================")
	fmt.Printf("  GoDesk (%s) — Remote Desktop em Go\n", rendezvous.Version)
	if hostSrv != nil {
		fmt.Printf("  Host ID:         %s\n", cfg.ID)
		fmt.Printf("  Senha Temp.:     %s\n", cfg.Password)
		fmt.Printf("  Acesso Direto:   %s (NaCl=%v)\n", *directAddr, settings.SecureDirect)
		if settings.RendezvousServer != "" {
			fmt.Printf("  Rendezvous:      %s\n", settings.RendezvousServer)
		}
	}
	if webSrv != nil {
		fmt.Printf("  Interface App:   %s\n", webURL)
	}
	fmt.Println("====================================================")

	errCh := make(chan error, 2)
	if lanSvc != nil {
		go lanSvc.Run(ctx)
	}
	if hostSrv != nil {
		go func() { errCh <- hostSrv.Run(ctx) }()
	}
	if webSrv != nil {
		go func() { errCh <- webSrv.Run(ctx) }()
		if !*noWindow && !*afterUpdate {
			useSoftwareGPU := *softwareGPU || settings.SoftwareVideo
			go func() {
				if waitForHTTPReady(*webAddr, 5*time.Second) {
					openAppWindow(webURL, useSoftwareGPU)
				}
			}()
		}
	}

	select {
	case <-ctx.Done():
		log.Println("shutting down GoDesk...")
	case err := <-errCh:
		if err != nil {
			log.Fatalf("fatal error: %v", err)
		}
	}
}
