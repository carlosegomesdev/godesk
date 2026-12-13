package server

import (
	"io"
	"net"
	"sync"
	"time"
)

const (
	// relayPairTimeout is how long one side waits for the other to join.
	relayPairTimeout = 30 * time.Second
	maxRelayHello    = 4 * 1024
)

// relay pairs two TCP connections that present the same UUID and pipes bytes between them.
type relay struct {
	maxPending  int
	maxSessions int
	logf        func(string, ...any)
	// soPermitidos (modo Amet): so UUIDs abertos pela sinalizacao, cada um por relayPairTimeout.
	soPermitidos bool
	permitidos   map[string]time.Time

	mu       sync.Mutex
	pending  map[string]*pendingConn
	sessions int
}

type pendingConn struct {
	conn  net.Conn
	timer *time.Timer
}

func newRelay(maxPending, maxSessions int, logf func(string, ...any), soPermitidos bool) *relay {
	return &relay{
		maxPending:   maxPending,
		maxSessions:  maxSessions,
		logf:         logf,
		pending:      make(map[string]*pendingConn),
		soPermitidos: soPermitidos,
		permitidos:   make(map[string]time.Time),
	}
}

// permitir libera o UUID de uma sessao aberta pela sinalizacao (so tem efeito no modo Amet).
func (r *relay) permitir(uuid string) {
	if !r.soPermitidos {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	agora := time.Now()
	for u, venc := range r.permitidos {
		if !agora.Before(venc) {
			delete(r.permitidos, u)
		}
	}
	r.permitidos[uuid] = agora.Add(relayPairTimeout)
}

// aceitaLocked diz se o UUID pode entrar no relay; no modo Amet, so UUID permitido e ainda no prazo.
// Chamado com r.mu travado.
func (r *relay) aceitaLocked(uuid string) bool {
	if !r.soPermitidos {
		return true
	}
	venc, ok := r.permitidos[uuid]
	return ok && time.Now().Before(venc)
}

func (r *relay) handle(conn net.Conn) {
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(30 * time.Second)
	}

	// The first frame must be RequestRelay{uuid}. Read it unbuffered so that every
	// byte after it is forwarded untouched.
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	msg, err := readRendezvous(conn, maxRelayHello)
	if err != nil || msg.RequestRelay == nil || msg.RequestRelay.UUID == "" || len(msg.RequestRelay.UUID) > 64 {
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	uuid := msg.RequestRelay.UUID

	r.mu.Lock()
	if !r.aceitaLocked(uuid) {
		r.mu.Unlock()
		r.logf("[relay] uuid nao aberto pela sinalizacao, recusado (%s)", conn.RemoteAddr())
		_ = conn.Close()
		return
	}
	other, ok := r.pending[uuid]
	if ok {
		delete(r.pending, uuid)
		// Sessao formada: o UUID nao serve para uma terceira conexao.
		delete(r.permitidos, uuid)
		other.timer.Stop()
		if r.sessions >= r.maxSessions {
			r.mu.Unlock()
			_ = conn.Close()
			_ = other.conn.Close()
			r.logf("[relay] session limit reached, refusing uuid=%s", uuid)
			return
		}
		r.sessions++
		r.mu.Unlock()
		r.logf("[relay] paired %s <-> %s (uuid=%s)", other.conn.RemoteAddr(), conn.RemoteAddr(), uuid)
		r.pipe(other.conn, conn)
		r.mu.Lock()
		r.sessions--
		r.mu.Unlock()
		return
	}
	if len(r.pending) >= r.maxPending {
		r.mu.Unlock()
		_ = conn.Close()
		return
	}
	pc := &pendingConn{conn: conn}
	pc.timer = time.AfterFunc(relayPairTimeout, func() {
		r.mu.Lock()
		if cur, ok := r.pending[uuid]; ok && cur == pc {
			delete(r.pending, uuid)
		}
		r.mu.Unlock()
		_ = conn.Close()
	})
	r.pending[uuid] = pc
	r.mu.Unlock()
}

// pipe copies in both directions until either side closes.
func (r *relay) pipe(a, b net.Conn) {
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			_ = a.Close()
			_ = b.Close()
		})
	}
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		buf := make([]byte, 64*1024)
		_, _ = io.CopyBuffer(dst, src, buf)
		closeBoth()
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	<-done
}
