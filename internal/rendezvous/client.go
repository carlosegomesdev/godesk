package rendezvous

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"godesk/internal/crypto"
	"godesk/internal/protocol"
	"godesk/internal/transport"
)

const (
	// Numeric protocol version (dot-separated integers).
	Version = "1.4.0"
	// RegInterval is the UDP heartbeat period. It must stay below common NAT UDP
	// mapping timeouts (often 30s) so the server can always reach the host.
	RegInterval    = 12 * time.Second
	ConnectTimeout = 10 * time.Second
)

// Built-in GoDesk server (cmd/godesk-server) used when the user sets none.
// Release builds set them with:
//
//	-ldflags "-X godesk/internal/rendezvous.DefaultRendezvousServer=host -X godesk/internal/rendezvous.DefaultServerPublicKey=base64"
var (
	DefaultRendezvousServer = "209.250.254.15"
	DefaultServerPublicKey  = "OeVuKk5nlHiXp+APNn0Y3pC1Iwpwn44JGqrQCsWqmBw="
)

// EnsurePort appends defaultPort if host does not specify one.
func EnsurePort(host string, defaultPort int) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(host, fmt.Sprintf("%d", defaultPort))
}

// Config configures a GoDesk peer's connection to a signaling/relay server pair.
type Config struct {
	ID               string
	UUID             []byte
	Identity         *crypto.Identity
	RendezvousServer string // host[:21116]
	RelayServer      string // host[:21117], optional override
	ServerPublicKey  string // base64 Ed25519 public key of signaling server (optional)
	LicenceKey       string // optional access token for signaling/relay server
	// Token: ficha de sessao do Amet (12/12/2026, amet.go); o servidor em modo Amet exige.
	Token string
}

// IncomingRelayHandler is invoked when a relayed peer connection is paired via the relay server.
type IncomingRelayHandler func(conn *transport.FramedConn, secure bool)

// Mediator registers the local host with the signaling server (UDP 21116) and accepts incoming relay/punch requests.
type Mediator struct {
	cfg     Config
	onConn  IncomingRelayHandler
	mu      sync.Mutex
	keyConf bool
	online  bool
}

func NewMediator(cfg Config, onConn IncomingRelayHandler) *Mediator {
	if cfg.RendezvousServer == "" {
		cfg.RendezvousServer = DefaultRendezvousServer
		if cfg.ServerPublicKey == "" {
			cfg.ServerPublicKey = DefaultServerPublicKey
		}
	}
	return &Mediator{cfg: cfg, onConn: onConn}
}

func (m *Mediator) IsOnline() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.online
}

func (m *Mediator) Server() string {
	return m.cfg.RendezvousServer
}

// Run blocks until ctx is cancelled, maintaining registration with the signaling server over UDP.
func (m *Mediator) Run(ctx context.Context) error {
	addrStr := EnsurePort(m.cfg.RendezvousServer, PortRendezvous)
	if addrStr == "" {
		return errors.New("rendezvous: empty server address")
	}

	udpAddr, err := net.ResolveUDPAddr("udp", addrStr)
	if err != nil {
		return fmt.Errorf("rendezvous: resolve %s: %w", addrStr, err)
	}
	conn, err := net.DialUDP("udp", nil, udpAddr)
	if err != nil {
		return fmt.Errorf("rendezvous: dial udp %s: %w", addrStr, err)
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	log.Printf("[rendezvous] registered mediator loop for ID %s -> %s", m.cfg.ID, addrStr)

	sendRegister := func() {
		m.mu.Lock()
		confirmed := m.keyConf
		m.mu.Unlock()

		var msg *protocol.RendezvousMessage
		if !confirmed && m.cfg.Identity != nil {
			msg = &protocol.RendezvousMessage{
				RegisterPk: &protocol.RegisterPk{
					ID:   m.cfg.ID,
					UUID: m.cfg.UUID,
					PK:   m.cfg.Identity.PublicKey,
				},
			}
		} else {
			msg = &protocol.RendezvousMessage{
				RegisterPeer: &protocol.RegisterPeer{
					ID:     m.cfg.ID,
					Serial: 0,
				},
			}
		}
		if _, err := conn.Write(msg.Marshal()); err != nil && ctx.Err() == nil {
			log.Printf("[rendezvous] send register error: %v", err)
		}
	}

	sendRegister()
	ticker := time.NewTicker(RegInterval)
	defer ticker.Stop()

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sendRegister()
			}
		}
	}()

	buf := make([]byte, 64*1024)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("rendezvous: udp read: %w", err)
		}
		msg, err := protocol.UnmarshalRendezvousMessage(buf[:n])
		if err != nil {
			continue
		}
		m.handleMessage(ctx, conn, msg)
	}
}

func (m *Mediator) handleMessage(ctx context.Context, udpConn *net.UDPConn, msg *protocol.RendezvousMessage) {
	switch {
	case msg.RegisterPeerResponse != nil:
		m.mu.Lock()
		m.online = true
		m.mu.Unlock()
		if msg.RegisterPeerResponse.RequestPK && m.cfg.Identity != nil {
			pkMsg := &protocol.RendezvousMessage{
				RegisterPk: &protocol.RegisterPk{
					ID:   m.cfg.ID,
					UUID: m.cfg.UUID,
					PK:   m.cfg.Identity.PublicKey,
				},
			}
			_, _ = udpConn.Write(pkMsg.Marshal())
		}

	case msg.RegisterPkResponse != nil:
		if msg.RegisterPkResponse.Result == protocol.RegisterPkOK {
			m.mu.Lock()
			m.keyConf = true
			m.online = true
			m.mu.Unlock()
			log.Printf("[rendezvous] public key confirmed by signaling server (id=%s)", m.cfg.ID)
		} else {
			log.Printf("[rendezvous] register_pk result=%d", msg.RegisterPkResponse.Result)
		}

	case msg.PunchHole != nil:
		ph := msg.PunchHole
		relayHost := m.pickRelay(ph.RelayServer)
		uuid := crypto.GenerateUUIDv4()
		go m.createRelaySession(ctx, ph.SocketAddr, relayHost, uuid, true, true)

	case msg.FetchLocalAddr != nil:
		fla := msg.FetchLocalAddr
		relayHost := m.pickRelay(fla.RelayServer)
		uuid := crypto.GenerateUUIDv4()
		go m.createRelaySession(ctx, fla.SocketAddr, relayHost, uuid, true, true)

	case msg.RequestRelay != nil:
		rr := msg.RequestRelay
		relayHost := m.pickRelay(rr.RelayServer)
		go m.createRelaySession(ctx, rr.SocketAddr, relayHost, rr.UUID, rr.Secure, false)
	}
}

func (m *Mediator) pickRelay(fromServer string) string {
	if m.cfg.RelayServer != "" {
		return EnsurePort(m.cfg.RelayServer, PortRelay)
	}
	if fromServer != "" {
		return EnsurePort(fromServer, PortRelay)
	}
	host, _, err := net.SplitHostPort(EnsurePort(m.cfg.RendezvousServer, PortRendezvous))
	if err != nil {
		host = m.cfg.RendezvousServer
	}
	return EnsurePort(host, PortRelay)
}

func (m *Mediator) createRelaySession(ctx context.Context, peerSockAddr []byte, relayHost, uuid string, secure, initiate bool) {
	// Step 1: Notify signaling server with RelayResponse over TCP:21116.
	rvAddr := EnsurePort(m.cfg.RendezvousServer, PortRendezvous)
	d := net.Dialer{Timeout: ConnectTimeout}
	ctrlConn, err := d.DialContext(ctx, "tcp", rvAddr)
	if err != nil {
		log.Printf("[rendezvous] dial signaling server for relay response failed: %v", err)
		return
	}
	fc := transport.NewFramedConn(ctrlConn)
	resp := &protocol.RelayResponse{
		SocketAddr: peerSockAddr,
		Version:    Version,
	}
	if initiate {
		resp.UUID = uuid
		resp.RelayServer = relayHost
		resp.ID = m.cfg.ID
	}
	_ = fc.SendRendezvous(&protocol.RendezvousMessage{RelayResponse: resp})
	_ = fc.Close()

	// Step 2: Connect to relay server (TCP:21117) and send RequestRelay with matching UUID.
	relayConn, err := d.DialContext(ctx, "tcp", relayHost)
	if err != nil {
		log.Printf("[rendezvous] dial relay %s failed: %v", relayHost, err)
		return
	}
	framedRelay := transport.NewFramedConn(relayConn)
	err = framedRelay.SendRendezvous(&protocol.RendezvousMessage{
		RequestRelay: &protocol.RequestRelay{
			LicenceKey: m.cfg.LicenceKey,
			UUID:       uuid,
		},
	})
	if err != nil {
		_ = framedRelay.Close()
		log.Printf("[rendezvous] send RequestRelay to relay failed: %v", err)
		return
	}

	log.Printf("[rendezvous] relay tunnel paired via %s (uuid=%s)", relayHost, uuid)
	if m.onConn != nil {
		m.onConn(framedRelay, secure)
	}
}

// RelayDialResult holds the paired stream and optional verified peer Ed25519 public key.
type RelayDialResult struct {
	Conn       *transport.FramedConn
	PeerPubKey ed25519.PublicKey
	Secure     bool
}

// recvNonKeyExchange reads the next RendezvousMessage, skipping server KeyExchange prompts.
func recvNonKeyExchange(fc *transport.FramedConn) (*protocol.RendezvousMessage, error) {
	for i := 0; i < 4; i++ {
		msg, err := fc.RecvRendezvous()
		if err != nil {
			return nil, err
		}
		if msg.KeyExchange != nil {
			continue
		}
		return msg, nil
	}
	return nil, errors.New("rendezvous: unexpected key exchange loop")
}

// DialPeerViaRendezvous resolves a peer ID via the signaling server and establishes a direct or relayed connection.
func DialPeerViaRendezvous(ctx context.Context, cfg Config, peerID string, forceRelay bool) (*RelayDialResult, error) {
	if cfg.RendezvousServer == "" {
		cfg.RendezvousServer = DefaultRendezvousServer
		if cfg.ServerPublicKey == "" {
			cfg.ServerPublicKey = DefaultServerPublicKey
		}
	}
	rvAddr := EnsurePort(cfg.RendezvousServer, PortRendezvous)
	if rvAddr == "" {
		return nil, errors.New("rendezvous: server address required for ID connection")
	}

	var rsPub ed25519.PublicKey
	if cfg.ServerPublicKey != "" {
		if raw, err := base64.StdEncoding.DecodeString(cfg.ServerPublicKey); err == nil && len(raw) == ed25519.PublicKeySize {
			rsPub = ed25519.PublicKey(raw)
		}
	}

	d := net.Dialer{Timeout: ConnectTimeout}
	ctrlConn, err := d.DialContext(ctx, "tcp", rvAddr)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: dial %s: %w", rvAddr, err)
	}
	fc := transport.NewFramedConn(ctrlConn)
	defer fc.Close()
	_ = fc.SetReadDeadline(time.Now().Add(ConnectTimeout))

	err = fc.SendRendezvous(&protocol.RendezvousMessage{
		PunchHoleRequest: &protocol.PunchHoleRequest{
			ID:         peerID,
			NatType:    protocol.NatTypeSymmetric,
			LicenceKey: cfg.LicenceKey,
			Token:      cfg.Token,
			ConnType:   protocol.ConnTypeDefault,
			Version:    Version,
			ForceRelay: forceRelay,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("rendezvous: send PunchHoleRequest: %w", err)
	}

	reply, err := recvNonKeyExchange(fc)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: recv response: %w", err)
	}

	var (
		relayHost  string
		relayUUID  string
		signedIDPK []byte
	)

	switch {
	case reply.PunchHoleResponse != nil:
		phr := reply.PunchHoleResponse
		if phr.HasFailure {
			return nil, fmt.Errorf("rendezvous: peer %s unavailable (failure=%d, %s)", peerID, phr.Failure, phr.OtherFailure)
		}
		if phr.OtherFailure != "" {
			return nil, fmt.Errorf("rendezvous: %s", phr.OtherFailure)
		}
		relayHost = phr.RelayServer
		signedIDPK = phr.PK
	case reply.RelayResponse != nil:
		rr := reply.RelayResponse
		if rr.RefuseReason != "" {
			return nil, fmt.Errorf("rendezvous: refused: %s", rr.RefuseReason)
		}
		relayHost = rr.RelayServer
		relayUUID = rr.UUID
		signedIDPK = rr.PK
	default:
		return nil, errors.New("rendezvous: unexpected reply message from signaling server")
	}

	var peerPub ed25519.PublicKey
	if len(signedIDPK) > 0 {
		if len(rsPub) == ed25519.PublicKeySize {
			if idpk, err := crypto.VerifyIdPk(signedIDPK, rsPub); err == nil && idpk.ID == peerID {
				peerPub = ed25519.PublicKey(idpk.PK)
			}
		} else if idpk, err := crypto.ParseUnsignedIdPk(signedIDPK); err == nil && idpk.ID == peerID {
			peerPub = ed25519.PublicKey(idpk.PK)
		}
	}

	if relayHost == "" {
		if cfg.RelayServer != "" {
			relayHost = cfg.RelayServer
		} else {
			h, _, _ := net.SplitHostPort(rvAddr)
			relayHost = h
		}
	}
	relayHost = EnsurePort(relayHost, PortRelay)

	// If peer didn't already initiate a relay UUID, request one via signaling server.
	if relayUUID == "" {
		relayUUID = crypto.GenerateUUIDv4()
		reqConn, err := d.DialContext(ctx, "tcp", rvAddr)
		if err != nil {
			return nil, fmt.Errorf("rendezvous: dial signaling server for RequestRelay: %w", err)
		}
		rfc := transport.NewFramedConn(reqConn)
		_ = rfc.SetReadDeadline(time.Now().Add(ConnectTimeout))
		err = rfc.SendRendezvous(&protocol.RendezvousMessage{
			RequestRelay: &protocol.RequestRelay{
				ID:          peerID,
				UUID:        relayUUID,
				RelayServer: relayHost,
				Secure:      true,
				LicenceKey:  cfg.LicenceKey,
				Token:       cfg.Token,
				ConnType:    protocol.ConnTypeDefault,
			},
		})
		if err != nil {
			_ = rfc.Close()
			return nil, fmt.Errorf("rendezvous: send RequestRelay: %w", err)
		}
		rrMsg, err := recvNonKeyExchange(rfc)
		_ = rfc.Close()
		if err != nil {
			return nil, fmt.Errorf("rendezvous: wait RelayResponse: %w", err)
		}
		if rrMsg.RelayResponse != nil && rrMsg.RelayResponse.RefuseReason != "" {
			return nil, fmt.Errorf("rendezvous: relay refused: %s", rrMsg.RelayResponse.RefuseReason)
		}
	}

	// Dial relay server and send RequestRelay with matching UUID.
	relayConn, err := d.DialContext(ctx, "tcp", relayHost)
	if err != nil {
		return nil, fmt.Errorf("rendezvous: dial relay %s: %w", relayHost, err)
	}
	framed := transport.NewFramedConn(relayConn)
	err = framed.SendRendezvous(&protocol.RendezvousMessage{
		RequestRelay: &protocol.RequestRelay{
			ID:         peerID,
			UUID:       relayUUID,
			LicenceKey: cfg.LicenceKey,
			ConnType:   protocol.ConnTypeDefault,
		},
	})
	if err != nil {
		_ = framed.Close()
		return nil, fmt.Errorf("rendezvous: relay RequestRelay: %w", err)
	}

	return &RelayDialResult{
		Conn:       framed,
		PeerPubKey: peerPub,
		Secure:     true,
	}, nil
}
