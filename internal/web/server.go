package web

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"godesk/internal/clipboard"
	"godesk/internal/host"
	"godesk/internal/lan"
	"godesk/internal/protocol"
	"godesk/internal/rendezvous"
	"godesk/internal/updater"
	"godesk/internal/viewer"
)

//go:embed static/*
var staticFiles embed.FS

type HostChatEntry struct {
	From string `json:"from"`
	Text string `json:"text"`
	Time string `json:"time"`
}

// RecentPeer represents a saved remote peer in the Recents / Favorites grid.
type RecentPeer struct {
	Target        string `json:"target"`
	Alias         string `json:"alias,omitempty"`
	Hostname      string `json:"hostname,omitempty"`
	Platform      string `json:"platform,omitempty"`
	UseRendezvous bool   `json:"useRendezvous,omitempty"`
	Favorite      bool   `json:"favorite,omitempty"`
	Password      string `json:"password,omitempty"`
	LastConnected int64  `json:"lastConnected"`
}

// AppSettings represents user-editable settings persisted to godesk.json.
type AppSettings struct {
	Theme            string           `json:"theme"` // "dark" or "light"
	FPS              int              `json:"fps"`
	JPEGQuality      int              `json:"jpegQuality"`
	SoftwareVideo    bool             `json:"softwareVideo"`
	SecureDirect     bool             `json:"secureDirect"`
	Permissions      host.Permissions `json:"permissions"`
	RendezvousServer string           `json:"rendezvousServer"`
	RelayServer      string           `json:"relayServer"`
	ServerPublicKey  string           `json:"serverPublicKey"`
}

// Store abstracts persistence of settings and recent peers.
type Store interface {
	GetSettings() AppSettings
	SaveSettings(s AppSettings) error
	GetRecents() []RecentPeer
	UpsertRecent(p RecentPeer) []RecentPeer
	ToggleFavorite(target string) []RecentPeer
	DeleteRecent(target string) []RecentPeer
}

// Server serves the embedded GoDesk Desktop App UI and bridges WebSocket sessions.
type Server struct {
	addr       string
	hostServer *host.Server
	lanSvc     *lan.Service
	store      Store
	clip       clipboard.Provider
	onShutdown func()

	chatMu    sync.Mutex
	hostChats []HostChatEntry

	updateMu   sync.RWMutex
	lastUpdate *updater.CheckResult

	// amet: ponte com o escritorio virtual Amet (amet.go, 12/12/2026).
	amet *ponteAmet
}

func NewServer(addr string, hostSrv *host.Server, lanSvc *lan.Service, store Store, onShutdown func()) *Server {
	return &Server{
		addr:       addr,
		hostServer: hostSrv,
		lanSvc:     lanSvc,
		store:      store,
		clip:       clipboard.New(),
		onShutdown: onShutdown,
		amet:       novaPonteAmet(DefaultAmetOrigins),
	}
}

// RecordHostChat stores an incoming host chat message so the local UI can display it.
func (s *Server) RecordHostChat(from, text string) {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	s.hostChats = append(s.hostChats, HostChatEntry{
		From: from,
		Text: text,
		Time: time.Now().Format("15:04:05"),
	})
	if len(s.hostChats) > 100 {
		s.hostChats = s.hostChats[len(s.hostChats)-100:]
	}
}

func (s *Server) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return err
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/host/chat", s.handleHostChat)
	mux.HandleFunc("/api/host/password", s.handleHostPassword)
	mux.HandleFunc("/api/host/settings", s.handleSettings)
	mux.HandleFunc("/api/host/disconnect", s.handleHostDisconnect)
	mux.HandleFunc("/api/peers/recent", s.handleRecents)
	mux.HandleFunc("/api/lan/probe", s.handleLANProbe)
	mux.HandleFunc("/api/local/clipboard", s.handleLocalClipboard)
	mux.HandleFunc("/api/update/check", s.handleUpdateCheck)
	mux.HandleFunc("/api/update/apply", s.handleUpdateApply)
	mux.HandleFunc("/api/shutdown", s.handleShutdown)
	mux.HandleFunc("/ws/viewer", s.handleViewerWS)
	s.registrarRotasAmet(mux)

	// Background automatic update check on startup and every 30 minutes.
	go func() {
		checkOnce := func() {
			checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			if res, err := updater.Check(checkCtx); err == nil {
				s.updateMu.Lock()
				s.lastUpdate = res
				s.updateMu.Unlock()
			}
		}
		time.Sleep(3 * time.Second)
		checkOnce()
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				checkOnce()
			}
		}
	}()

	srv := &http.Server{
		Addr: s.addr,
		// 12/12/2026 Carlos Batista - protegerOrigem: outros sites nao chamam a API local (amet.go).
		Handler: s.protegerOrigem(mux),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("[web] GoDesk App UI available at http://%s", s.addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	s.chatMu.Lock()
	chats := make([]HostChatEntry, len(s.hostChats))
	copy(chats, s.hostChats)
	s.chatMu.Unlock()

	resp := map[string]any{
		"version":    updater.Version,
		"hostActive": s.hostServer != nil,
		"hostChats":  chats,
	}
	s.updateMu.RLock()
	if s.lastUpdate != nil {
		resp["update"] = s.lastUpdate
	}
	s.updateMu.RUnlock()
	if s.hostServer != nil {
		cfg := s.hostServer.Config()
		ps := s.hostServer.PasswordSettings()
		active := s.hostServer.ActiveSessions()
		resp["id"] = cfg.ID
		resp["password"] = ps.TemporaryPassword
		resp["hasFixedPassword"] = ps.FixedPassword != ""
		resp["passwordMode"] = ps.Mode
		resp["directAddr"] = cfg.DirectAddr
		resp["secureDirect"] = cfg.SecureDirect
		resp["permissions"] = s.hostServer.Permissions()
		resp["sessions"] = len(active)
		resp["activeSessions"] = active
		if cfg.Identity != nil {
			resp["publicKey"] = cfg.Identity.PublicKeyBase64()
		}
		rvLabel := s.hostServer.RendezvousServer()
		if rvLabel == rendezvous.DefaultRendezvousServer {
			rvLabel = "Rede Pública"
		}
		resp["rendezvous"] = rvLabel
		resp["rendezvousOnline"] = s.hostServer.RendezvousOnline()
	}
	if s.store != nil {
		resp["settings"] = s.store.GetSettings()
		resp["recents"] = s.store.GetRecents()
	}
	if s.lanSvc != nil {
		resp["lanPeers"] = s.lanSvc.Peers()
	} else {
		resp["lanPeers"] = []lan.Peer{}
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleHostPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.hostServer == nil {
		http.Error(w, "host inactive", http.StatusBadRequest)
		return
	}
	var body struct {
		FixedPassword      *string `json:"fixedPassword"`
		PasswordMode       string  `json:"passwordMode"`
		RegenerateTempPass bool    `json:"regenerateTemp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	ps, err := s.hostServer.UpdatePasswordSettings(body.FixedPassword, body.PasswordMode, body.RegenerateTempPass)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"password":         ps.TemporaryPassword,
		"hasFixedPassword": ps.FixedPassword != "",
		"passwordMode":     ps.Mode,
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var next AppSettings
	if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if next.Theme != "light" && next.Theme != "dark" {
		next.Theme = "dark"
	}
	if next.FPS < 1 || next.FPS > 60 {
		next.FPS = 20
	}
	if next.JPEGQuality < 10 || next.JPEGQuality > 100 {
		next.JPEGQuality = 65
	}

	if s.hostServer != nil {
		s.hostServer.SetPermissions(next.Permissions)
		s.hostServer.SetSecureDirect(next.SecureDirect)
		s.hostServer.SetVideoDefaults(next.FPS, next.JPEGQuality)
	}
	if s.store != nil {
		if err := s.store.SaveSettings(next); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(next)
}

func (s *Server) handleHostDisconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		SessionID uint64 `json:"sessionId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if s.hostServer != nil {
		s.hostServer.DisconnectSession(body.SessionID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRecents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || s.store == nil {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Action string     `json:"action"` // "upsert", "favorite", "delete"
		Target string     `json:"target"`
		Peer   RecentPeer `json:"peer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	var updated []RecentPeer
	switch body.Action {
	case "upsert":
		updated = s.store.UpsertRecent(body.Peer)
	case "favorite":
		updated = s.store.ToggleFavorite(body.Target)
	case "delete":
		updated = s.store.DeleteRecent(body.Target)
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"recents": updated})
}

func (s *Server) handleLANProbe(w http.ResponseWriter, r *http.Request) {
	if s.lanSvc != nil {
		s.lanSvc.Probe()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"lanPeers": s.lanSvc.Peers()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLocalClipboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		txt, _ := s.clip.ReadText()
		_ = json.NewEncoder(w).Encode(map[string]string{"text": txt})
	case http.MethodPost:
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		_ = s.clip.WriteText(body.Text)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	res, err := updater.Check(ctx)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "currentVersion": updater.Version})
		return
	}
	s.updateMu.Lock()
	s.lastUpdate = res
	s.updateMu.Unlock()
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	info, err := updater.Check(ctx)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	if !info.UpdateAvailable {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "Você já está na versão mais recente (" + updater.Version + ")."})
		return
	}
	if info.DownloadURL == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "Nenhum binário compatível com este sistema foi encontrado na release " + info.LatestVersion + "."})
		return
	}
	if err := updater.Apply(ctx, info); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":  "updating",
		"version": info.LatestVersion,
	})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if s.onShutdown != nil {
		go func() {
			time.Sleep(350 * time.Millisecond)
			s.onShutdown()
		}()
	}
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	if s.onShutdown != nil {
		go func() {
			time.Sleep(150 * time.Millisecond)
			s.onShutdown()
		}()
	}
}

func (s *Server) handleHostChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Text == "" {
		http.Error(w, "invalid text", http.StatusBadRequest)
		return
	}
	if s.hostServer != nil {
		s.hostServer.BroadcastChat(body.Text)
		s.RecordHostChat("Host (Você)", body.Text)
	}
	w.WriteHeader(http.StatusNoContent)
}

type wsClientMsg struct {
	Type string `json:"type"`

	// connect
	Target           string                    `json:"target"`
	Password         string                    `json:"password"`
	RememberPassword bool                      `json:"rememberPassword"`
	UseRendezvous    bool                      `json:"useRendezvous"`
	RendezvousServer string                    `json:"rendezvousServer"`
	RelayServer      string                    `json:"relayServer"`
	ServerPublicKey  string                    `json:"serverPublicKey"`
	ForceRelay       bool                      `json:"forceRelay"`
	SupportedCodecs  *viewer.CodecCapabilities `json:"supportedCodecs,omitempty"`
	// Token: ficha de sessao do Amet (12/12/2026, amet.go); presente = sessao aberta pelo Amet.
	Token string `json:"token,omitempty"`

	// mouse
	Mask int32 `json:"mask"`
	X    int32 `json:"x"`
	Y    int32 `json:"y"`

	// key
	Down       bool   `json:"down"`
	Press      bool   `json:"press"`
	ControlKey int32  `json:"controlKey"`
	HasControl bool   `json:"hasControl"`
	Unicode    uint32 `json:"unicode"`
	Seq        string `json:"seq"`

	// chat & clipboard
	Text string `json:"text"`

	// display & quality options
	Display       int32 `json:"display"`
	ImageQuality  int32 `json:"imageQuality"`
	CustomQuality int32 `json:"customQuality"`
	CustomFPS     int32 `json:"customFps"`

	// files
	Path          string `json:"path"`
	NewName       string `json:"newName"`
	FileName      string `json:"fileName"`
	DataB64       string `json:"dataB64"`
	IncludeHidden bool   `json:"includeHidden"`
	IsDir         bool   `json:"isDir"`
}

func (s *Server) handleViewerWS(w http.ResponseWriter, r *http.Request) {
	ws, err := Upgrade(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer ws.Close()

	sendJSON := func(v any) {
		b, err := json.Marshal(v)
		if err == nil {
			_ = ws.WriteText(b)
		}
	}

	var (
		clientMu sync.Mutex
		client   *viewer.Client
	)
	setClient := func(c *viewer.Client) {
		clientMu.Lock()
		old := client
		client = c
		clientMu.Unlock()
		if old != nil {
			_ = old.Close()
		}
	}
	getClient := func() *viewer.Client {
		clientMu.Lock()
		defer clientMu.Unlock()
		return client
	}
	defer setClient(nil)

	type dlState struct {
		name string
		data []byte
	}
	var dlMu sync.Mutex
	downloads := make(map[int32]*dlState)

	for {
		op, payload, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if op != OpText {
			continue
		}
		var m wsClientMsg
		if err := json.Unmarshal(payload, &m); err != nil {
			continue
		}

		switch m.Type {
		case "connect":
			setClient(nil)
			rvSrv := m.RendezvousServer
			relaySrv := m.RelayServer
			srvKey := m.ServerPublicKey
			if s.store != nil {
				st := s.store.GetSettings()
				if rvSrv == "" {
					rvSrv = st.RendezvousServer
				}
				if relaySrv == "" {
					relaySrv = st.RelayServer
				}
				if srvKey == "" {
					srvKey = st.ServerPublicKey
				}
			}

			// Smart zero-config target resolution:
			// 1. Own ID -> loopback direct TCP (instant)
			// 2. LAN ID -> LAN direct TCP (no internet needed)
			// 3. IP/host:port -> direct TCP
			// 4. Remote numeric ID -> Rendezvous (custom or built-in public server automatically)
			resolvedTarget, useRv := s.resolveTarget(m.Target, m.UseRendezvous)
			// 12/12/2026 Carlos Batista - sessao do Amet (com ficha) ou build em modo Amet: sempre pelo
			// servidor do Amet embutido no build, pelo ID (nunca LAN/IP direto, que nao passaria pela ficha).
			if m.Token != "" || rendezvous.SoAmet() {
				if m.Token != "" {
					resolvedTarget, useRv = strings.ReplaceAll(m.Target, " ", ""), true
				}
				if rendezvous.SoAmet() {
					rvSrv, relaySrv, srvKey = rendezvous.DefaultRendezvousServer, "", rendezvous.DefaultServerPublicKey
				}
			}
			if useRv && rvSrv == "" {
				rvSrv = rendezvous.DefaultRendezvousServer
				if srvKey == "" {
					srvKey = rendezvous.DefaultServerPublicKey
				}
			}

			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			c, err := viewer.Connect(ctx, viewer.ConnectOptions{
				Target:           resolvedTarget,
				Password:         m.Password,
				UseRendezvous:    useRv,
				RendezvousServer: rvSrv,
				RelayServer:      relaySrv,
				ServerPublicKey:  srvKey,
				ForceRelay:       m.ForceRelay || useRv,
				SupportedCodecs:  m.SupportedCodecs,
				Token:            m.Token,
			}, viewer.Callbacks{
				OnVideoFrame: func(codec string, data []byte, key bool, display int32) {
					var tag byte = 0x01 // JPEG
					switch codec {
					case "h264":
						tag = 0x02
					case "vp8":
						tag = 0x03
					case "vp9":
						tag = 0x04
					case "av1":
						tag = 0x05
					}
					var flags byte
					if key {
						flags = 0x01
					}
					pkt := make([]byte, 2+len(data))
					pkt[0] = tag
					pkt[1] = flags
					copy(pkt[2:], data)
					_ = ws.WriteBinary(pkt)
				},
				OnChat: func(text string) {
					sendJSON(map[string]any{
						"type": "chat",
						"from": "Remoto",
						"text": text,
						"time": time.Now().Format("15:04:05"),
					})
				},
				OnClipboard: func(text string) {
					sendJSON(map[string]any{
						"type": "clipboard",
						"text": text,
					})
				},
				OnDelay: func(rttMs int64) {
					sendJSON(map[string]any{"type": "delay", "rtt": rttMs})
				},
				OnFileResponse: func(resp *protocol.FileResponse) {
					switch {
					case resp.Dir != nil:
						if resp.Dir.ID > 0 && len(resp.Dir.Entries) == 1 {
							dlMu.Lock()
							downloads[resp.Dir.ID] = &dlState{name: resp.Dir.Entries[0].Name}
							dlMu.Unlock()
							return
						}
						entries := make([]map[string]any, 0, len(resp.Dir.Entries))
						for _, e := range resp.Dir.Entries {
							entries = append(entries, map[string]any{
								"name":     e.Name,
								"type":     int32(e.EntryType),
								"size":     e.Size,
								"modified": e.ModifiedTime,
								"hidden":   e.IsHidden,
							})
						}
						sendJSON(map[string]any{
							"type":    "fs_dir",
							"path":    resp.Dir.Path,
							"entries": entries,
						})
					case resp.Block != nil:
						dlMu.Lock()
						st := downloads[resp.Block.ID]
						if st == nil {
							st = &dlState{name: "download.bin"}
							downloads[resp.Block.ID] = st
						}
						st.data = append(st.data, resp.Block.Data...)
						dlMu.Unlock()
					case resp.Done != nil:
						dlMu.Lock()
						st := downloads[resp.Done.ID]
						delete(downloads, resp.Done.ID)
						dlMu.Unlock()
						if st != nil {
							sendJSON(map[string]any{
								"type":    "fs_download_ready",
								"name":    st.name,
								"dataB64": base64.StdEncoding.EncodeToString(st.data),
							})
						} else {
							sendJSON(map[string]any{"type": "fs_done", "id": resp.Done.ID})
						}
					case resp.Error != nil:
						dlMu.Lock()
						delete(downloads, resp.Error.ID)
						dlMu.Unlock()
						sendJSON(map[string]any{"type": "fs_error", "error": resp.Error.Error})
					}
				},
				OnClose: func(reason string) {
					sendJSON(map[string]any{"type": "disconnected", "reason": reason})
				},
			})
			cancel()
			if err != nil {
				sendJSON(map[string]any{"type": "error", "error": err.Error()})
				continue
			}
			setClient(c)
			pi := c.PeerInfo()

			// Save to Recents automatically.
			if s.store != nil {
				savedPw := ""
				if m.RememberPassword {
					savedPw = m.Password
				}
				s.store.UpsertRecent(RecentPeer{
					Target:        m.Target,
					Hostname:      pi.Hostname,
					Platform:      pi.Platform,
					UseRendezvous: m.UseRendezvous,
					Password:      savedPw,
					LastConnected: time.Now().Unix(),
				})
			}

			displays := make([]map[string]any, 0, len(pi.Displays))
			for idx, d := range pi.Displays {
				displays = append(displays, map[string]any{
					"index":  idx,
					"name":   d.Name,
					"x":      d.X,
					"y":      d.Y,
					"width":  d.Width,
					"height": d.Height,
				})
			}
			sendJSON(map[string]any{
				"type":      "connected",
				"encrypted": c.IsEncrypted(),
				"peer": map[string]any{
					"username":       pi.Username,
					"hostname":       pi.Hostname,
					"platform":       pi.Platform,
					"version":        pi.Version,
					"currentDisplay": pi.CurrentDisplay,
					"displays":       displays,
				},
			})
			// Ensure host sends a fresh keyframe after the browser initializes its canvas/decoder.
			_ = c.RequestRefresh()

		case "disconnect":
			setClient(nil)
			sendJSON(map[string]any{"type": "disconnected", "reason": "user requested"})

		case "mouse":
			if c := getClient(); c != nil {
				_ = c.SendMouse(&protocol.MouseEvent{Mask: m.Mask, X: m.X, Y: m.Y})
			}

		case "key":
			if c := getClient(); c != nil {
				ev := &protocol.KeyEvent{
					Down:  m.Down,
					Press: m.Press,
					Mode:  protocol.KeyboardModeLegacy,
				}
				if m.HasControl {
					ev.ControlKey = protocol.ControlKey(m.ControlKey)
					ev.HasControl = true
				} else if m.Seq != "" {
					ev.Seq = m.Seq
				} else if m.Unicode != 0 {
					ev.Unicode = m.Unicode
					ev.HasUnicode = true
				}
				_ = c.SendKey(ev)
			}

		case "chat":
			if c := getClient(); c != nil && m.Text != "" {
				_ = c.SendChat(m.Text)
			}

		case "clipboard":
			if c := getClient(); c != nil {
				_ = c.SendClipboard(m.Text)
			}

		case "option":
			if c := getClient(); c != nil {
				_ = c.SendOption(m.ImageQuality, m.CustomQuality, m.CustomFPS)
			}

		case "switch_display":
			if c := getClient(); c != nil {
				_ = c.SwitchDisplay(m.Display)
			}

		case "refresh":
			if c := getClient(); c != nil {
				_ = c.RequestRefresh()
			}

		case "ping":
			if c := getClient(); c != nil {
				_ = c.SendPing()
			}

		case "fs_list":
			if c := getClient(); c != nil {
				_ = c.ReadDir(m.Path, m.IncludeHidden)
			}

		case "fs_mkdir":
			if c := getClient(); c != nil {
				_ = c.CreateDir(m.Path)
			}

		case "fs_delete":
			if c := getClient(); c != nil {
				if m.IsDir {
					_ = c.RemoveDir(m.Path, true)
				} else {
					_ = c.RemoveFile(m.Path)
				}
			}

		case "fs_rename":
			if c := getClient(); c != nil {
				_ = c.Rename(m.Path, m.NewName)
			}

		case "fs_download":
			if c := getClient(); c != nil {
				_, _ = c.DownloadFile(m.Path)
			}

		case "fs_upload":
			if c := getClient(); c != nil {
				raw, err := base64.StdEncoding.DecodeString(m.DataB64)
				if err != nil {
					sendJSON(map[string]any{"type": "fs_error", "error": "invalid base64 upload"})
					continue
				}
				if _, err := c.UploadFile(m.Path, m.FileName, raw); err != nil {
					sendJSON(map[string]any{"type": "fs_error", "error": err.Error()})
				}
			}
		}
	}
}

func isNumericPeerID(s string) bool {
	if len(s) < 6 || len(s) > 12 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (s *Server) resolveTarget(raw string, forceRv bool) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	compact := strings.ReplaceAll(trimmed, " ", "")

	// Direct IP or host:port entered explicitly.
	if !forceRv && (strings.Contains(trimmed, ".") || strings.Contains(trimmed, ":")) {
		return trimmed, false
	}

	if isNumericPeerID(compact) {
		// 1. Connecting to own ID -> loopback direct TCP.
		if s.hostServer != nil && compact == s.hostServer.Config().ID {
			port := fmt.Sprintf("%d", rendezvous.PortDirect)
			if _, p, err := net.SplitHostPort(s.hostServer.Config().DirectAddr); err == nil && p != "" {
				port = p
			}
			return net.JoinHostPort("127.0.0.1", port), false
		}
		// 2. Peer discovered on local network (LAN UDP 21119) -> direct LAN TCP.
		if s.lanSvc != nil {
			if peer, ok := s.lanSvc.LookupByID(compact); ok {
				port := peer.DirectPort
				if port <= 0 {
					port = rendezvous.PortDirect
				}
				return net.JoinHostPort(peer.IP, fmt.Sprintf("%d", port)), false
			}
		}
		// 3. Remote ID -> automatic Rendezvous (public or custom).
		return compact, true
	}

	return trimmed, forceRv
}
