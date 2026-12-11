package lan

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"runtime"
	"sync"
	"time"

	"godesk/internal/rendezvous"
)

const (
	DiscoveryPort = rendezvous.PortLANDiscov // 21119 (matching RustDesk src/lan.rs)
	PeerTTL       = 30 * time.Second
)

// Peer represents a GoDesk device discovered on the local network.
type Peer struct {
	ID         string `json:"id"`
	Hostname   string `json:"hostname"`
	Platform   string `json:"platform"`
	IP         string `json:"ip"`
	DirectPort int    `json:"directPort"`
	Version    string `json:"version"`
	LastSeen   int64  `json:"lastSeen"`
}

type beaconPacket struct {
	Magic      string `json:"magic"`
	Type       string `json:"type"` // "announce" or "probe"
	ID         string `json:"id"`
	Hostname   string `json:"hostname"`
	Platform   string `json:"platform"`
	DirectPort int    `json:"directPort"`
	Version    string `json:"version"`
}

const beaconMagic = "GODESK_LAN_V1"

// Service broadcasts local host availability and discovers other GoDesk peers on the LAN.
type Service struct {
	selfID     string
	directPort int
	hostname   string
	platform   string

	mu    sync.RWMutex
	peers map[string]Peer
}

func NewService(selfID string, directPort int) *Service {
	host, _ := os.Hostname()
	if host == "" {
		host = "GoDesk"
	}
	plat := "Linux"
	switch runtime.GOOS {
	case "windows":
		plat = "Windows"
	case "darwin":
		plat = "Mac OS"
	}
	if directPort <= 0 {
		directPort = rendezvous.PortDirect
	}
	return &Service{
		selfID:     selfID,
		directPort: directPort,
		hostname:   host,
		platform:   plat,
		peers:      make(map[string]Peer),
	}
}

// Peers returns currently active LAN peers (excluding self).
func (s *Service) Peers() []Peer {
	cutoff := time.Now().Add(-PeerTTL).Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Peer, 0, len(s.peers))
	for k, p := range s.peers {
		if p.LastSeen < cutoff {
			delete(s.peers, k)
			continue
		}
		out = append(out, p)
	}
	return out
}

// LookupByID resolves a 9-digit GoDesk peer ID discovered on the local network.
func (s *Service) LookupByID(id string) (Peer, bool) {
	cutoff := time.Now().Add(-PeerTTL).Unix()
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.peers {
		if p.ID == id && p.LastSeen >= cutoff {
			return p, true
		}
	}
	return Peer{}, false
}

// Probe sends a UDP broadcast probe asking peers on the LAN to announce immediately.
func (s *Service) Probe() {
	pkt := beaconPacket{
		Magic: beaconMagic,
		Type:  "probe",
		ID:    s.selfID,
	}
	s.broadcast(pkt)
}

func (s *Service) announce() {
	pkt := beaconPacket{
		Magic:      beaconMagic,
		Type:       "announce",
		ID:         s.selfID,
		Hostname:   s.hostname,
		Platform:   s.platform,
		DirectPort: s.directPort,
		Version:    rendezvous.Version,
	}
	s.broadcast(pkt)
}

func (s *Service) broadcast(pkt beaconPacket) {
	raw, err := json.Marshal(pkt)
	if err != nil {
		return
	}
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{
		IP:   net.IPv4bcast,
		Port: DiscoveryPort,
	})
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write(raw)
}

// Run listens for LAN beacons and announces periodically until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: DiscoveryPort}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		// Port may be in use by another instance or firewall; degrade gracefully.
		return
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	s.announce()
	s.Probe()

	ticker := time.NewTicker(8 * time.Second)
	defer ticker.Stop()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.announce()
			}
		}
	}()

	buf := make([]byte, 4096)
	for {
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		var pkt beaconPacket
		if err := json.Unmarshal(buf[:n], &pkt); err != nil || pkt.Magic != beaconMagic {
			continue
		}
		if pkt.ID == "" || pkt.ID == s.selfID {
			continue
		}
		if pkt.Type == "probe" {
			s.announce()
			continue
		}
		if pkt.Type == "announce" {
			port := pkt.DirectPort
			if port <= 0 {
				port = rendezvous.PortDirect
			}
			key := fmt.Sprintf("%s@%s", pkt.ID, remote.IP.String())
			s.mu.Lock()
			s.peers[key] = Peer{
				ID:         pkt.ID,
				Hostname:   pkt.Hostname,
				Platform:   pkt.Platform,
				IP:         remote.IP.String(),
				DirectPort: port,
				Version:    pkt.Version,
				LastSeen:   time.Now().Unix(),
			}
			s.mu.Unlock()
		}
	}
}
