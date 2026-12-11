package host

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"godesk/internal/capture"
	"godesk/internal/clipboard"
	"godesk/internal/crypto"
	"godesk/internal/fs"
	"godesk/internal/input"
	"godesk/internal/protocol"
	"godesk/internal/rendezvous"
	"godesk/internal/transport"
)

const (
	HandshakeTimeout = 15 * time.Second
	IdleTimeout      = 45 * time.Second
)

// PasswordMode controls which passwords are accepted.
const (
	PasswordModeBoth      = "both"      // accepts both temporary and fixed password
	PasswordModePermanent = "permanent" // accepts only fixed password
	PasswordModeTemporary = "temporary" // accepts only temporary password
)

// PasswordSettings holds current host access password configuration.
type PasswordSettings struct {
	TemporaryPassword string
	FixedPassword     string
	Mode              string
}

// Permissions controls what connected viewers are allowed to do on this host.
type Permissions struct {
	AllowKeyboard     bool `json:"allowKeyboard"`
	AllowClipboard    bool `json:"allowClipboard"`
	AllowFileTransfer bool `json:"allowFileTransfer"`
}

func DefaultPermissions() Permissions {
	return Permissions{
		AllowKeyboard:     true,
		AllowClipboard:    true,
		AllowFileTransfer: true,
	}
}

// SessionInfo describes an active incoming session for the Host Connection Manager UI.
type SessionInfo struct {
	ID          uint64 `json:"id"`
	PeerID      string `json:"peerId"`
	PeerName    string `json:"peerName"`
	RemoteAddr  string `json:"remoteAddr"`
	ConnectedAt string `json:"connectedAt"`
	Encrypted   bool   `json:"encrypted"`
}

// Config holds GoDesk Host server configuration.
type Config struct {
	ID               string
	Password         string // temporary/session password
	FixedPassword    string // permanent/fixed password
	PasswordMode     string // "both", "permanent", or "temporary"
	Permissions      *Permissions
	DirectAddr       string // e.g. ":21118"
	SecureDirect     bool   // true = require NaCl handshake on direct connections
	Identity         *crypto.Identity
	Rendezvous       *rendezvous.Config
	FPS              int
	JPEGQuality      int
	OnChat           func(peerName, text string)
	OnPasswordChange func(s PasswordSettings) error
}

type session struct {
	id          uint64
	peerID      string
	peerName    string
	remoteAddr  string
	connectedAt string
	encrypted   bool
	conn        *transport.FramedConn
	displayIdx  atomic.Int32
	jpegQuality atomic.Int32
	fps         atomic.Int32
	refreshCh   chan struct{}
	fsMgr       *fs.Manager
}

// Server accepts remote desktop sessions over direct TCP (21118) and signaling/relay routing.
type Server struct {
	cfg      Config
	perms    Permissions
	capturer capture.Capturer
	injector input.Injector
	clip     clipboard.Provider

	mu       sync.RWMutex
	sessions map[uint64]*session
	nextID   atomic.Uint64
	listener net.Listener
	mediator *rendezvous.Mediator
	lastClip string
}

func NewServer(cfg Config) (*Server, error) {
	if cfg.DirectAddr == "" {
		cfg.DirectAddr = fmt.Sprintf(":%d", rendezvous.PortDirect)
	}
	if cfg.FPS <= 0 {
		cfg.FPS = 20
	}
	if cfg.JPEGQuality <= 0 || cfg.JPEGQuality > 100 {
		cfg.JPEGQuality = 65
	}
	if cfg.Identity == nil {
		id, err := crypto.GenerateIdentity()
		if err != nil {
			return nil, err
		}
		cfg.Identity = id
	}
	if cfg.ID == "" {
		cfg.ID = crypto.GeneratePeerID()
	}
	if cfg.Password == "" {
		cfg.Password = crypto.RandomAlphaNum(8)
	}
	if cfg.PasswordMode == "" {
		cfg.PasswordMode = PasswordModeBoth
	}

	capImpl, err := capture.NewCapturer()
	if err != nil {
		return nil, err
	}

	perms := DefaultPermissions()
	if cfg.Permissions != nil {
		perms = *cfg.Permissions
	}

	return &Server{
		cfg:      cfg,
		perms:    perms,
		capturer: capImpl,
		injector: input.NewInjector(),
		clip:     clipboard.New(),
		sessions: make(map[uint64]*session),
	}, nil
}

func (s *Server) Permissions() Permissions {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.perms
}

func (s *Server) SetPermissions(p Permissions) {
	s.mu.Lock()
	s.perms = p
	s.mu.Unlock()
}

func (s *Server) SetSecureDirect(enabled bool) {
	s.mu.Lock()
	s.cfg.SecureDirect = enabled
	s.mu.Unlock()
}

func (s *Server) SetVideoDefaults(fps, quality int) {
	s.mu.Lock()
	if fps >= 1 && fps <= 60 {
		s.cfg.FPS = fps
	}
	if quality >= 10 && quality <= 100 {
		s.cfg.JPEGQuality = quality
	}
	s.mu.Unlock()
}

func (s *Server) ActiveSessions() []SessionInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SessionInfo, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, SessionInfo{
			ID:          sess.id,
			PeerID:      sess.peerID,
			PeerName:    sess.peerName,
			RemoteAddr:  sess.remoteAddr,
			ConnectedAt: sess.connectedAt,
			Encrypted:   sess.encrypted,
		})
	}
	return out
}

func (s *Server) DisconnectSession(id uint64) bool {
	s.mu.RLock()
	sess := s.sessions[id]
	s.mu.RUnlock()
	if sess == nil {
		return false
	}
	_ = sess.conn.SendMessage(&protocol.Message{
		Misc: &protocol.Misc{CloseReason: "Encerrado pelo Host"},
	})
	_ = sess.conn.Close()
	return true
}

func (s *Server) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// PasswordSettings returns the current temporary/fixed password configuration.
func (s *Server) PasswordSettings() PasswordSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return PasswordSettings{
		TemporaryPassword: s.cfg.Password,
		FixedPassword:     s.cfg.FixedPassword,
		Mode:              s.cfg.PasswordMode,
	}
}

// UpdatePasswordSettings updates fixed/temporary passwords and mode live (persisting via OnPasswordChange).
func (s *Server) UpdatePasswordSettings(fixedPassword *string, mode string, regenTemp bool) (PasswordSettings, error) {
	s.mu.Lock()
	next := PasswordSettings{
		TemporaryPassword: s.cfg.Password,
		FixedPassword:     s.cfg.FixedPassword,
		Mode:              s.cfg.PasswordMode,
	}
	if fixedPassword != nil {
		next.FixedPassword = *fixedPassword
	}
	if regenTemp {
		next.TemporaryPassword = crypto.RandomAlphaNum(8)
	}
	switch mode {
	case PasswordModeBoth, PasswordModePermanent, PasswordModeTemporary:
		next.Mode = mode
	case "":
		// keep current mode
	default:
		s.mu.Unlock()
		return PasswordSettings{}, fmt.Errorf("invalid password mode: %q", mode)
	}
	if next.Mode == PasswordModePermanent && next.FixedPassword == "" {
		s.mu.Unlock()
		return PasswordSettings{}, errors.New("defina uma senha fixa antes de ativar o modo somente senha fixa")
	}

	s.cfg.Password = next.TemporaryPassword
	s.cfg.FixedPassword = next.FixedPassword
	s.cfg.PasswordMode = next.Mode
	cb := s.cfg.OnPasswordChange
	s.mu.Unlock()

	if cb != nil {
		if err := cb(next); err != nil {
			return next, err
		}
	}
	return next, nil
}

func (s *Server) verifyLoginPassword(salt, challenge string, received []byte) bool {
	ps := s.PasswordSettings()
	allowTemp := ps.Mode == PasswordModeBoth || ps.Mode == PasswordModeTemporary
	allowFixed := ps.Mode == PasswordModeBoth || ps.Mode == PasswordModePermanent

	if allowFixed && ps.FixedPassword != "" && crypto.VerifyPassword(ps.FixedPassword, salt, challenge, received) {
		return true
	}
	if allowTemp && ps.TemporaryPassword != "" && crypto.VerifyPassword(ps.TemporaryPassword, salt, challenge, received) {
		return true
	}
	return false
}

func (s *Server) SessionCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.sessions)
}

func (s *Server) RendezvousOnline() bool {
	s.mu.RLock()
	m := s.mediator
	s.mu.RUnlock()
	if m == nil {
		return false
	}
	return m.IsOnline()
}

func (s *Server) RendezvousServer() string {
	s.mu.RLock()
	m := s.mediator
	s.mu.RUnlock()
	if m == nil {
		return ""
	}
	return m.Server()
}

// BroadcastChat sends a chat message from the local host operator to all active sessions.
func (s *Server) BroadcastChat(text string) {
	msg := &protocol.Message{
		Misc: &protocol.Misc{
			ChatMessage: &protocol.ChatMessage{Text: text},
		},
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sess := range s.sessions {
		_ = sess.conn.SendMessage(msg)
	}
}

// Run starts the Direct TCP listener and optional Rendezvous mediator until ctx is cancelled.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.DirectAddr)
	if err != nil {
		return fmt.Errorf("host: listen %s: %w", s.cfg.DirectAddr, err)
	}
	return s.ServeListener(ctx, ln)
}

// ServeListener serves incoming direct connections on an existing net.Listener.
func (s *Server) ServeListener(ctx context.Context, ln net.Listener) error {
	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		_ = ln.Close()
		_ = s.capturer.Close()
	}()

	log.Printf("[host] listening for direct connections on %s (ID=%s, secure_direct=%v)",
		ln.Addr().String(), s.cfg.ID, s.cfg.SecureDirect)

	if s.cfg.Rendezvous != nil && s.cfg.Rendezvous.RendezvousServer != "" {
		med := rendezvous.NewMediator(*s.cfg.Rendezvous, func(fc *transport.FramedConn, secure bool) {
			go s.handleConn(ctx, fc, secure)
		})
		s.mu.Lock()
		s.mediator = med
		s.mu.Unlock()
		go func() {
			for ctx.Err() == nil {
				if err := med.Run(ctx); err != nil && ctx.Err() == nil {
					log.Printf("[host] rendezvous mediator disconnected: %v (retrying in 5s)", err)
					select {
					case <-ctx.Done():
						return
					case <-time.After(5 * time.Second):
					}
				}
			}
		}()
	}

	go s.clipboardWatchLoop(ctx)

	for {
		rawConn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Printf("[host] accept error: %v", err)
			continue
		}
		fc := transport.NewFramedConn(rawConn)
		go s.handleConn(ctx, fc, s.Config().SecureDirect)
	}
}

func (s *Server) clipboardWatchLoop(ctx context.Context) {
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if s.SessionCount() == 0 || !s.Permissions().AllowClipboard {
			continue
		}
		txt, err := s.clip.ReadText()
		if err != nil || txt == "" {
			continue
		}
		s.mu.Lock()
		changed := txt != s.lastClip
		if changed {
			s.lastClip = txt
		}
		s.mu.Unlock()
		if !changed {
			continue
		}
		msg := &protocol.Message{
			Clipboard: &protocol.Clipboard{
				Format:  protocol.ClipboardFormatText,
				Content: []byte(txt),
			},
		}
		s.mu.RLock()
		for _, sess := range s.sessions {
			_ = sess.conn.SendMessage(msg)
		}
		s.mu.RUnlock()
	}
}

func (s *Server) handleConn(ctx context.Context, fc *transport.FramedConn, secure bool) {
	defer fc.Close()
	remote := fc.RemoteAddr().String()
	log.Printf("[host] incoming connection from %s (secure=%v)", remote, secure)

	_ = fc.SetReadDeadline(time.Now().Add(HandshakeTimeout))

	// Phase 1: Optional Ed25519 SignedId + NaCl Box ephemeral key exchange.
	if secure {
		if err := s.runIdentityHandshake(fc); err != nil {
			log.Printf("[host] handshake failed (%s): %v", remote, err)
			return
		}
	}

	// Phase 2: Salted SHA-256 Challenge-Response authentication.
	salt := crypto.RandomAlphaNum(6)
	challenge := crypto.RandomAlphaNum(6)
	if err := fc.SendMessage(&protocol.Message{
		Hash: &protocol.Hash{Salt: salt, Challenge: challenge},
	}); err != nil {
		log.Printf("[host] send Hash failed (%s): %v", remote, err)
		return
	}

	loginMsg, err := fc.RecvMessage()
	if err != nil || loginMsg.LoginRequest == nil {
		log.Printf("[host] expected LoginRequest from %s: %v", remote, err)
		return
	}
	lr := loginMsg.LoginRequest

	if !s.verifyLoginPassword(salt, challenge, lr.Password) {
		log.Printf("[host] wrong password from %s (peer=%s)", remote, lr.MyName)
		_ = fc.SendMessage(&protocol.Message{
			LoginResponse: &protocol.LoginResponse{Error: "Wrong Password"},
		})
		return
	}

	// Authorized: lift pre-auth packet cap and send PeerInfo.
	fc.SetMaxPacketLen(transport.DefaultMaxPacketSize)
	_ = fc.SetReadDeadline(time.Time{})

	peerInfo := s.buildPeerInfo()
	if err := fc.SendMessage(&protocol.Message{
		LoginResponse: &protocol.LoginResponse{PeerInfo: peerInfo},
	}); err != nil {
		log.Printf("[host] send LoginResponse failed (%s): %v", remote, err)
		return
	}

	sessID := s.nextID.Add(1)
	cfgSnap := s.Config()
	sess := &session{
		id:          sessID,
		peerID:      lr.MyID,
		peerName:    lr.MyName,
		remoteAddr:  remote,
		connectedAt: time.Now().Format("15:04:05"),
		encrypted:   fc.IsEncrypted(),
		conn:        fc,
		refreshCh:   make(chan struct{}, 1),
		fsMgr:       fs.NewManager(),
	}
	sess.fps.Store(int32(cfgSnap.FPS))
	sess.jpegQuality.Store(int32(cfgSnap.JPEGQuality))
	defer sess.fsMgr.Close()

	s.mu.Lock()
	s.sessions[sessID] = sess
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.sessions, sessID)
		s.mu.Unlock()
		log.Printf("[host] session #%d (%s) closed", sessID, remote)
	}()

	log.Printf("[host] session #%d authenticated: %s (%s) encrypted=%v",
		sessID, remote, lr.MyName, fc.IsEncrypted())

	sessCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Start video streaming loop unless file-transfer-only session.
	if lr.FileTransfer == nil {
		go s.videoLoop(sessCtx, sess)
	} else {
		// Automatically send initial directory listing for file transfer sessions.
		sess.fsMgr.HandleAction(&protocol.FileAction{
			ReadDir: &protocol.ReadDir{
				Path:          lr.FileTransfer.Dir,
				IncludeHidden: lr.FileTransfer.ShowHidden,
			},
		}, fc.SendMessage)
	}

	// Periodic TestDelay keepalive.
	go s.keepaliveLoop(sessCtx, fc)

	// Main receive loop.
	for {
		_ = fc.SetReadDeadline(time.Now().Add(IdleTimeout))
		msg, err := fc.RecvMessage()
		if err != nil {
			return
		}
		s.dispatchMessage(sess, msg)
	}
}

func (s *Server) runIdentityHandshake(fc *transport.FramedConn) error {
	ourPub, ourPriv, err := crypto.GenerateBoxKeypair()
	if err != nil {
		return err
	}
	advertised := crypto.KxVersion0
	signed := crypto.SignIdPk(s.cfg.ID, ourPub, advertised, s.cfg.Identity.PrivateKey)

	if err := fc.SendMessage(&protocol.Message{
		SignedId: &protocol.SignedId{ID: signed},
	}); err != nil {
		return err
	}

	reply, err := fc.RecvMessage()
	if err != nil {
		return err
	}
	if reply.PublicKey == nil {
		return errors.New("expected PublicKey in handshake")
	}
	pk := reply.PublicKey
	if len(pk.AsymmetricValue) == 0 {
		// Peer requested plaintext fallback.
		return nil
	}
	if len(pk.AsymmetricValue) != crypto.KeySize {
		return fmt.Errorf("invalid peer public key length: %d", len(pk.AsymmetricValue))
	}
	if pk.KxVersion > advertised {
		return fmt.Errorf("unsupported kx_version %d (advertised %d)", pk.KxVersion, advertised)
	}

	symKey, err := crypto.DecodeSymmetricKeyMsg(pk.SymmetricValue, pk.AsymmetricValue, ourPriv)
	if err != nil {
		return err
	}
	cipher := crypto.NewStreamCipher(symKey, false, &crypto.KxTranscript{
		InitiatorPK: pk.AsymmetricValue,
		ResponderPK: ourPub[:],
		Advertised:  advertised,
		Picked:      pk.KxVersion,
	})
	fc.SetCipher(cipher)
	return nil
}

func (s *Server) buildPeerInfo() *protocol.PeerInfo {
	hostname, _ := os.Hostname()
	username := "user"
	if u, err := user.Current(); err == nil && u.Username != "" {
		username = u.Username
	}
	platform := "Linux"
	switch runtime.GOOS {
	case "windows":
		platform = "Windows"
	case "darwin":
		platform = "Mac OS"
	}

	rawDisplays := s.capturer.Displays()
	displays := make([]*protocol.DisplayInfo, 0, len(rawDisplays))
	for _, d := range rawDisplays {
		displays = append(displays, d.ToProto())
	}

	return &protocol.PeerInfo{
		Username:       username,
		Hostname:       hostname,
		Platform:       platform,
		Displays:       displays,
		CurrentDisplay: 0,
		Version:        rendezvous.Version,
	}
}

func (s *Server) videoLoop(ctx context.Context, sess *session) {
	curFPS := int(sess.fps.Load())
	if curFPS <= 0 {
		curFPS = 20
	}
	ticker := time.NewTicker(time.Second / time.Duration(curFPS))
	defer ticker.Stop()

	var lastHash uint64
	firstFrame := true
	startTime := time.Now()
	lastSent := time.Time{}
	lastErrLog := time.Time{}
	suppressedErrs := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-sess.refreshCh:
			firstFrame = true
			if nextFPS := int(sess.fps.Load()); nextFPS > 0 && nextFPS != curFPS {
				curFPS = nextFPS
				ticker.Reset(time.Second / time.Duration(curFPS))
			}
		case <-ticker.C:
		}

		dispIdx := int(sess.displayIdx.Load())
		img, err := s.capturer.CaptureRGBA(dispIdx)
		if err != nil {
			if lastErrLog.IsZero() || time.Since(lastErrLog) >= 5*time.Second {
				log.Printf("[host] session #%d capture error (display=%d, suppressed=%d): %v", sess.id, dispIdx, suppressedErrs, err)
				lastErrLog = time.Now()
				suppressedErrs = 0
			} else {
				suppressedErrs++
			}
			continue
		}
		if !lastErrLog.IsZero() {
			log.Printf("[host] session #%d capture recovered (display=%d)", sess.id, dispIdx)
			lastErrLog = time.Time{}
			suppressedErrs = 0
		}

		h := capture.SampledHash(img)
		if !firstFrame && h == lastHash && time.Since(lastSent) < 3*time.Second {
			continue
		}

		q := int(sess.jpegQuality.Load())
		if q < 10 || q > 100 {
			q = 65
		}
		jpegBytes, err := capture.EncodeJPEG(img, q)
		if err != nil {
			if lastErrLog.IsZero() || time.Since(lastErrLog) >= 5*time.Second {
				log.Printf("[host] session #%d encode error: %v", sess.id, err)
				lastErrLog = time.Now()
			}
			continue
		}

		pts := time.Since(startTime).Milliseconds()
		vf := &protocol.Message{
			VideoFrame: &protocol.VideoFrame{
				Display: int32(dispIdx),
				JPEGs: &protocol.EncodedVideoFrames{
					Frames: []*protocol.EncodedVideoFrame{{
						Data: jpegBytes,
						Key:  firstFrame,
						Pts:  pts,
					}},
				},
			},
		}
		if err := sess.conn.SendMessage(vf); err != nil {
			return
		}
		lastHash = h
		lastSent = time.Now()
		firstFrame = false
	}
}

func (s *Server) keepaliveLoop(ctx context.Context, fc *transport.FramedConn) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			err := fc.SendMessage(&protocol.Message{
				TestDelay: &protocol.TestDelay{
					Time:       time.Now().UnixMilli(),
					FromClient: false,
				},
			})
			if err != nil {
				return
			}
		}
	}
}

func (s *Server) dispatchMessage(sess *session, msg *protocol.Message) {
	perms := s.Permissions()
	switch {
	case msg.MouseEvent != nil:
		if perms.AllowKeyboard {
			_ = s.injector.HandleMouse(msg.MouseEvent)
		}

	case msg.KeyEvent != nil:
		if perms.AllowKeyboard {
			_ = s.injector.HandleKey(msg.KeyEvent)
		}

	case msg.Clipboard != nil:
		if perms.AllowClipboard && msg.Clipboard.Format == protocol.ClipboardFormatText {
			txt := string(msg.Clipboard.Content)
			s.mu.Lock()
			s.lastClip = txt
			s.mu.Unlock()
			_ = s.clip.WriteText(txt)
		}

	case msg.TestDelay != nil:
		if msg.TestDelay.FromClient {
			_ = sess.conn.SendMessage(&protocol.Message{TestDelay: msg.TestDelay})
		}

	case msg.Misc != nil:
		m := msg.Misc
		if m.ChatMessage != nil {
			log.Printf("[host] chat from %s: %s", sess.peerName, m.ChatMessage.Text)
			if s.cfg.OnChat != nil {
				s.cfg.OnChat(sess.peerName, m.ChatMessage.Text)
			}
		}
		if m.SwitchDisplay != nil {
			sess.displayIdx.Store(m.SwitchDisplay.Display)
			select {
			case sess.refreshCh <- struct{}{}:
			default:
			}
		}
		if m.Option != nil {
			if m.Option.CustomImageQuality >= 10 && m.Option.CustomImageQuality <= 100 {
				sess.jpegQuality.Store(m.Option.CustomImageQuality)
			} else if m.Option.ImageQuality == 2 {
				sess.jpegQuality.Store(38) // Low / Speed
			} else if m.Option.ImageQuality == 3 {
				sess.jpegQuality.Store(65) // Balanced
			} else if m.Option.ImageQuality == 4 {
				sess.jpegQuality.Store(88) // Best
			}
			if m.Option.CustomFPS >= 1 && m.Option.CustomFPS <= 60 {
				sess.fps.Store(m.Option.CustomFPS)
			}
			select {
			case sess.refreshCh <- struct{}{}:
			default:
			}
		}
		if m.RefreshVideo {
			select {
			case sess.refreshCh <- struct{}{}:
			default:
			}
		}

	case msg.FileAction != nil:
		if !perms.AllowFileTransfer {
			_ = sess.conn.SendMessage(&protocol.Message{
				FileResponse: &protocol.FileResponse{
					Error: &protocol.FileTransferError{Error: "Transferência de arquivos desabilitada pelo Host"},
				},
			})
			return
		}
		sess.fsMgr.HandleAction(msg.FileAction, sess.conn.SendMessage)

	case msg.FileResponse != nil:
		if perms.AllowFileTransfer {
			sess.fsMgr.HandleIncomingResponse(msg.FileResponse, sess.conn.SendMessage)
		}

	case msg.ScreenshotRequest != nil:
		img, err := s.capturer.CaptureRGBA(int(msg.ScreenshotRequest.Display))
		resp := &protocol.ScreenshotResponse{SID: msg.ScreenshotRequest.SID}
		if err != nil {
			resp.Msg = err.Error()
		} else if data, err := capture.EncodeJPEG(img, 80); err != nil {
			resp.Msg = err.Error()
		} else {
			resp.Data = data
		}
		_ = sess.conn.SendMessage(&protocol.Message{ScreenshotResponse: resp})
	}
}
