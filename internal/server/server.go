// Package server implements the GoDesk signaling (rendezvous) and relay server.
//
// It lets two GoDesk peers on different networks find each other by Peer ID and
// exchange traffic through a TCP relay, without port forwarding on either side.
//
//   - UDP 21116: host registration and keep-alive (RegisterPk / RegisterPeer).
//   - TCP 21116: viewer connection requests (PunchHoleRequest / RequestRelay).
//   - TCP 21117: relay; pairs two TCP streams that present the same UUID.
//
// The relay only forwards bytes: sessions stay end-to-end encrypted between
// host and viewer (NaCl box/secretbox), so the server never sees screen data
// or passwords.
//
// Modo Amet (12/12/2026, Carlos Batista): com Config.Fichas, so junta host e viewer quando o
// pedido traz uma ficha valida assinada pelo servidor do Amet (usuario logado que recebeu
// "Permitir"), e o relay so aceita UUIDs que este servidor abriu (deixa de ser relay aberto).
package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"godesk/internal/ametficha"
	"godesk/internal/crypto"
	"godesk/internal/protocol"
	"godesk/internal/rendezvous"
)

const (
	// PeerTimeout is how long a host stays "online" after its last UDP heartbeat.
	PeerTimeout = 60 * time.Second
	// maxSignalFrame bounds signaling frames (they are a few hundred bytes).
	maxSignalFrame = 16 * 1024
	// signalIOTimeout bounds each TCP signaling exchange.
	signalIOTimeout = 15 * time.Second
	maxIDLen        = 64
)

// Config configures a GoDesk signaling + relay server.
type Config struct {
	RendezvousAddr string           // listen address for UDP+TCP signaling, e.g. ":21116"
	RelayAddr      string           // listen address for the TCP relay, e.g. ":21117"
	RelayHost      string           // public relay host[:port] announced to peers; empty = same host as the signaling server
	Identity       *crypto.Identity // server key that signs peer public keys (required)
	Store          *Store           // optional persistent ID -> key registry
	MaxPending     int              // max unpaired relay connections (default 1024)
	MaxSessions    int              // max active relay sessions (default 512)
	Logf           func(string, ...any)
	// Fichas liga o modo Amet: conexao so com ficha do Amet (nil = servidor aberto, como antes).
	Fichas *ametficha.Verificador
	// Limites de velocidade e de bytes por dia e por mes do relay (zero = sem limite).
	Limites LimitesRelay
	// ArquivoUsoRelay guarda o consumo do relay para os tetos valerem apos reiniciar (vazio = so memoria).
	ArquivoUsoRelay string
}

// Server runs the signaling and relay services.
type Server struct {
	cfg   Config
	udp   *net.UDPConn
	peers *registry
	relay *relay
}

// New validates cfg and returns a Server ready to Run.
func New(cfg Config) (*Server, error) {
	if cfg.Identity == nil {
		return nil, errors.New("server: identity is required")
	}
	if cfg.RendezvousAddr == "" {
		cfg.RendezvousAddr = fmt.Sprintf(":%d", rendezvous.PortRendezvous)
	}
	if cfg.RelayAddr == "" {
		cfg.RelayAddr = fmt.Sprintf(":%d", rendezvous.PortRelay)
	}
	if cfg.RelayHost != "" {
		cfg.RelayHost = rendezvous.EnsurePort(cfg.RelayHost, rendezvous.PortRelay)
	}
	if cfg.MaxPending <= 0 {
		cfg.MaxPending = 1024
	}
	if cfg.MaxSessions <= 0 {
		cfg.MaxSessions = 512
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	rl := newRelay(cfg.MaxPending, cfg.MaxSessions, cfg.Logf, cfg.Fichas != nil)
	rl.limites = cfg.Limites
	if cfg.ArquivoUsoRelay != "" {
		rl.carregarUso(cfg.ArquivoUsoRelay)
	}
	return &Server{
		cfg:   cfg,
		peers: newRegistry(cfg.Store),
		relay: rl,
	}, nil
}

// Run listens on all ports and blocks until ctx is cancelled or a listener fails.
func (s *Server) Run(ctx context.Context) error {
	udpAddr, err := net.ResolveUDPAddr("udp", s.cfg.RendezvousAddr)
	if err != nil {
		return fmt.Errorf("server: resolve udp %s: %w", s.cfg.RendezvousAddr, err)
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("server: listen udp %s: %w", s.cfg.RendezvousAddr, err)
	}
	s.udp = udpConn

	sigLn, err := net.Listen("tcp", s.cfg.RendezvousAddr)
	if err != nil {
		_ = udpConn.Close()
		return fmt.Errorf("server: listen tcp %s: %w", s.cfg.RendezvousAddr, err)
	}
	relayLn, err := net.Listen("tcp", s.cfg.RelayAddr)
	if err != nil {
		_ = udpConn.Close()
		_ = sigLn.Close()
		return fmt.Errorf("server: listen tcp %s: %w", s.cfg.RelayAddr, err)
	}
	return s.Serve(ctx, udpConn, sigLn, relayLn)
}

// Serve runs the server on already-open sockets (used by tests).
func (s *Server) Serve(ctx context.Context, udpConn *net.UDPConn, sigLn, relayLn net.Listener) error {
	s.udp = udpConn
	s.cfg.Logf("[server] signaling udp+tcp %s, relay tcp %s", sigLn.Addr(), relayLn.Addr())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.relay.gravarUsoAte(ctx, intervaloGravarUso)
	go func() {
		<-ctx.Done()
		_ = udpConn.Close()
		_ = sigLn.Close()
		_ = relayLn.Close()
	}()

	errc := make(chan error, 3)
	go func() { errc <- s.serveUDP(ctx) }()
	go func() { errc <- s.acceptLoop(ctx, sigLn, s.handleSignalConn) }()
	go func() { errc <- s.acceptLoop(ctx, relayLn, s.relay.handle) }()

	err := <-errc
	cancel()
	if ctx.Err() != nil && errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (s *Server) acceptLoop(ctx context.Context, ln net.Listener, handle func(net.Conn)) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return net.ErrClosed
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			return err
		}
		go handle(conn)
	}
}

// ---------------------------------------------------------------------------
// UDP: host registration and heartbeat.

func (s *Server) serveUDP(ctx context.Context) error {
	buf := make([]byte, 64*1024)
	for {
		n, addr, err := s.udp.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return net.ErrClosed
			}
			// Windows reports ICMP "port unreachable" from earlier sends as a read error; keep going.
			continue
		}
		msg, err := protocol.UnmarshalRendezvousMessage(buf[:n])
		if err != nil {
			continue
		}
		s.handleUDP(addr, msg)
	}
}

func (s *Server) sendUDP(addr *net.UDPAddr, msg *protocol.RendezvousMessage) {
	if _, err := s.udp.WriteToUDP(msg.Marshal(), addr); err != nil {
		s.cfg.Logf("[server] udp send to %s: %v", addr, err)
	}
}

func (s *Server) handleUDP(addr *net.UDPAddr, msg *protocol.RendezvousMessage) {
	switch {
	case msg.RegisterPeer != nil:
		id := msg.RegisterPeer.ID
		if !validID(id) {
			return
		}
		// Only refresh the address of a known peer coming from the address it registered from.
		// A new address must prove ownership again with RegisterPk (which carries the UUID).
		known := s.peers.heartbeat(id, addr)
		s.sendUDP(addr, &protocol.RendezvousMessage{
			RegisterPeerResponse: &protocol.RegisterPeerResponse{RequestPK: !known},
		})

	case msg.RegisterPk != nil:
		rp := msg.RegisterPk
		result := protocol.RegisterPkOK
		switch {
		case !validID(rp.ID):
			result = protocol.RegisterPkInvalidIDFormat
		case len(rp.PK) != 32 || len(rp.UUID) == 0 || len(rp.UUID) > 128:
			result = protocol.RegisterPkInvalidIDFormat
		default:
			result = s.peers.register(rp.ID, rp.UUID, rp.PK, addr)
		}
		if result == protocol.RegisterPkOK {
			s.cfg.Logf("[server] peer %s registered from %s", rp.ID, addr)
		} else {
			s.cfg.Logf("[server] peer %s register rejected (result=%d) from %s", rp.ID, result, addr)
		}
		s.sendUDP(addr, &protocol.RendezvousMessage{
			RegisterPkResponse: &protocol.RegisterPkResponse{Result: result},
		})
	}
}

// ---------------------------------------------------------------------------
// TCP: viewer connection requests.

func (s *Server) handleSignalConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(signalIOTimeout))

	for i := 0; i < 4; i++ {
		msg, err := readRendezvous(conn, maxSignalFrame)
		if err != nil {
			return
		}
		switch {
		case msg.PunchHoleRequest != nil:
			r := msg.PunchHoleRequest
			if !s.autorizado(conn, r.ID, r.Token) {
				return
			}
			s.pairViaRelay(conn, r.ID, "")
			return
		case msg.RequestRelay != nil:
			r := msg.RequestRelay
			if !s.autorizado(conn, r.ID, r.Token) {
				return
			}
			// Modo Amet: o UUID e sempre do servidor (o viewer nao escolhe com quem se junta no relay).
			uuid := r.UUID
			if s.cfg.Fichas != nil {
				uuid = ""
			}
			s.pairViaRelay(conn, r.ID, uuid)
			return
		case msg.RelayResponse != nil:
			// A host acknowledging a relay request: nothing else to do.
			return
		case msg.TestNatRequest != nil:
			_ = writeRendezvous(conn, &protocol.RendezvousMessage{
				TestNatResponse: &protocol.TestNatResponse{Port: int32(remotePort(conn))},
			})
		default:
			return
		}
	}
}

// pairViaRelay asks the host (over UDP) to join the relay with uuid, and tells the
// viewer (over its TCP connection) which UUID and relay to use.
func (s *Server) pairViaRelay(conn net.Conn, peerID, uuid string) {
	peer, ok := s.peers.lookup(peerID)
	if !ok {
		_ = writeRendezvous(conn, &protocol.RendezvousMessage{
			PunchHoleResponse: &protocol.PunchHoleResponse{HasFailure: true, Failure: protocol.PunchFailureIDNotExist},
		})
		return
	}
	if time.Since(peer.LastSeen) > PeerTimeout || peer.Addr == nil {
		_ = writeRendezvous(conn, &protocol.RendezvousMessage{
			PunchHoleResponse: &protocol.PunchHoleResponse{HasFailure: true, Failure: protocol.PunchFailureOffline},
		})
		return
	}

	if uuid == "" || len(uuid) > 64 {
		uuid = crypto.GenerateUUIDv4()
	}

	var viewerAddr []byte
	if ta, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		viewerAddr = rendezvous.EncodeAddr(ta.IP, ta.Port)
	}

	// Modo Amet: o relay so aceita os dois lados desta sessao.
	s.relay.permitir(uuid)

	// Ask the host to dial the relay with this UUID.
	s.sendUDP(peer.Addr, &protocol.RendezvousMessage{
		RequestRelay: &protocol.RequestRelay{
			UUID:        uuid,
			SocketAddr:  viewerAddr,
			RelayServer: s.cfg.RelayHost,
			Secure:      true,
		},
	})

	// Tell the viewer where to meet, with the host's key signed by this server.
	signed := crypto.SignAttached((&protocol.IdPk{ID: peerID, PK: peer.PK}).Marshal(), s.cfg.Identity.PrivateKey)
	_ = writeRendezvous(conn, &protocol.RendezvousMessage{
		RelayResponse: &protocol.RelayResponse{
			UUID:        uuid,
			RelayServer: s.cfg.RelayHost,
			PK:          signed,
			Version:     rendezvous.Version,
		},
	})
	s.cfg.Logf("[server] relay requested for peer %s by %s (uuid=%s)", peerID, conn.RemoteAddr(), uuid)
}

// autorizado confere a ficha do Amet (so no modo Amet) e responde a recusa ao viewer.
// A recusa nao diz o motivo exato ao cliente (so no log): nao ajuda quem tenta adivinhar fichas.
func (s *Server) autorizado(conn net.Conn, peerID, ficha string) bool {
	if s.cfg.Fichas == nil {
		return true
	}
	if err := s.cfg.Fichas.Validar(ficha, peerID); err != nil {
		s.cfg.Logf("[server] conexao recusada para peer %s de %s: %v", peerID, conn.RemoteAddr(), err)
		_ = writeRendezvous(conn, &protocol.RendezvousMessage{
			RelayResponse: &protocol.RelayResponse{RefuseReason: "acesso nao autorizado pelo Amet (peca acesso pelo Amet)"},
		})
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// Peer registry.

type peerEntry struct {
	UUID     []byte
	PK       []byte
	Addr     *net.UDPAddr
	LastSeen time.Time
}

type registry struct {
	mu    sync.Mutex
	peers map[string]*peerEntry
	store *Store
}

func newRegistry(store *Store) *registry {
	r := &registry{peers: make(map[string]*peerEntry), store: store}
	if store != nil {
		for id, rec := range store.All() {
			r.peers[id] = &peerEntry{UUID: rec.UUID, PK: rec.PK}
		}
	}
	return r
}

// register binds id to (uuid, pk). An ID already bound to another UUID is refused,
// so nobody can take over someone else's ID.
func (r *registry) register(id string, uuid, pk []byte, addr *net.UDPAddr) protocol.RegisterPkResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.peers[id]
	if ok && subtle.ConstantTimeCompare(e.UUID, uuid) != 1 {
		return protocol.RegisterPkUUIDMismatch
	}
	changed := !ok || subtle.ConstantTimeCompare(e.PK, pk) != 1
	if !ok {
		e = &peerEntry{UUID: append([]byte(nil), uuid...)}
		r.peers[id] = e
	}
	e.PK = append([]byte(nil), pk...)
	e.Addr = addr
	e.LastSeen = time.Now()
	if changed && r.store != nil {
		if err := r.store.Put(id, Record{UUID: e.UUID, PK: e.PK}); err != nil {
			log.Printf("[server] store: %v", err)
		}
	}
	return protocol.RegisterPkOK
}

// heartbeat refreshes a peer seen from the same address it registered from.
// It reports false when the peer must (re)send RegisterPk.
func (r *registry) heartbeat(id string, addr *net.UDPAddr) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.peers[id]
	if !ok || e.Addr == nil || !sameUDPAddr(e.Addr, addr) {
		return false
	}
	e.LastSeen = time.Now()
	return true
}

func (r *registry) lookup(id string) (peerEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.peers[id]
	if !ok {
		return peerEntry{}, false
	}
	return *e, true
}

func sameUDPAddr(a, b *net.UDPAddr) bool {
	return a.Port == b.Port && a.IP.Equal(b.IP)
}

func validID(id string) bool {
	if id == "" || len(id) > maxIDLen {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func remotePort(conn net.Conn) int {
	if ta, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return ta.Port
	}
	return 0
}
