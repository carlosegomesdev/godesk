package server

import (
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"godesk/internal/ametficha"
	"godesk/internal/crypto"
	"godesk/internal/protocol"
	"godesk/internal/rendezvous"
	"godesk/internal/transport"
)

// startServer runs a server on loopback ports and returns "127.0.0.1:port" for signaling and relay.
func startServer(t *testing.T, ctx context.Context) (sigAddr, relayAddr string, srvID *crypto.Identity) {
	t.Helper()
	return startServerCom(t, ctx, nil)
}

// startServerCom sobe o servidor com fichas (modo Amet) ou sem (nil = aberto).
func startServerCom(t *testing.T, ctx context.Context, fichas *ametficha.Verificador) (sigAddr, relayAddr string, srvID *crypto.Identity) {
	t.Helper()
	srvID, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	var (
		sigLn net.Listener
		udp   *net.UDPConn
	)
	// UDP and TCP signaling share one port number; retry if the UDP port is taken.
	for i := 0; i < 20; i++ {
		sigLn, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := sigLn.Addr().(*net.TCPAddr).Port
		udp, err = net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
		if err == nil {
			break
		}
		_ = sigLn.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	relayLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	srv, err := New(Config{
		RelayHost: relayLn.Addr().String(),
		Identity:  srvID,
		Logf:      t.Logf,
		Fichas:    fichas,
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ctx, udp, sigLn, relayLn) }()
	return sigLn.Addr().String(), relayLn.Addr().String(), srvID
}

func TestHostAndViewerPairThroughRelay(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	sigAddr, _, srvID := startServer(t, ctx)
	srvPub := srvID.PublicKeyBase64()

	hostID, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	const peerID = "123456789"

	hostConns := make(chan *transport.FramedConn, 1)
	med := rendezvous.NewMediator(rendezvous.Config{
		ID:               peerID,
		UUID:             []byte("test-uuid"),
		Identity:         hostID,
		RendezvousServer: sigAddr,
		ServerPublicKey:  srvPub,
	}, func(fc *transport.FramedConn, secure bool) { hostConns <- fc })
	go func() { _ = med.Run(ctx) }()

	// Wait until the server has confirmed the host's key.
	for !med.IsOnline() {
		select {
		case <-ctx.Done():
			t.Fatal("host never came online")
		case <-time.After(20 * time.Millisecond):
		}
	}

	res, err := rendezvous.DialPeerViaRendezvous(ctx, rendezvous.Config{
		RendezvousServer: sigAddr,
		ServerPublicKey:  srvPub,
	}, peerID, true)
	if err != nil {
		t.Fatalf("viewer dial: %v", err)
	}
	defer res.Conn.Close()

	if !bytes.Equal(res.PeerPubKey, hostID.PublicKey) {
		t.Fatalf("viewer got wrong host key from server")
	}

	var hostConn *transport.FramedConn
	select {
	case hostConn = <-hostConns:
	case <-ctx.Done():
		t.Fatal("host never received the relayed connection")
	}
	defer hostConn.Close()

	// Bytes flow both ways through the relay.
	if err := hostConn.SendBytes([]byte("hello from host")); err != nil {
		t.Fatal(err)
	}
	got, err := res.Conn.RecvBytes()
	if err != nil || string(got) != "hello from host" {
		t.Fatalf("viewer recv = %q, %v", got, err)
	}
	if err := res.Conn.SendBytes([]byte("hello from viewer")); err != nil {
		t.Fatal(err)
	}
	got, err = hostConn.RecvBytes()
	if err != nil || string(got) != "hello from viewer" {
		t.Fatalf("host recv = %q, %v", got, err)
	}
}

func TestUnknownAndOfflinePeers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sigAddr, _, _ := startServer(t, ctx)

	_, err := rendezvous.DialPeerViaRendezvous(ctx, rendezvous.Config{RendezvousServer: sigAddr}, "999999999", true)
	if err == nil {
		t.Fatal("expected an error for an unknown ID")
	}
}

func TestRegisterRefusesIDTakeover(t *testing.T) {
	r := newRegistry(nil)
	addr := &net.UDPAddr{IP: net.IPv4(1, 2, 3, 4), Port: 5000}
	pk := bytes.Repeat([]byte{1}, 32)
	if res := r.register("111", []byte("owner"), pk, addr); res != 0 {
		t.Fatalf("first register = %d", res)
	}
	other := &net.UDPAddr{IP: net.IPv4(5, 6, 7, 8), Port: 6000}
	if res := r.register("111", []byte("attacker"), bytes.Repeat([]byte{2}, 32), other); res == 0 {
		t.Fatal("another UUID took over an existing ID")
	}
	if r.heartbeat("111", other) {
		t.Fatal("heartbeat from a different address must not move the peer")
	}
	if !r.heartbeat("111", addr) {
		t.Fatal("heartbeat from the registered address must be accepted")
	}
}

func TestRelayForwardsBytesAfterHello(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, relayAddr, _ := startServer(t, ctx)

	dial := func() net.Conn {
		c, err := net.Dial("tcp", relayAddr)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a, b := dial(), dial()
	defer a.Close()
	defer b.Close()

	// Send hello and payload in one write: the payload must not be swallowed.
	for _, c := range []net.Conn{a, b} {
		var buf bytes.Buffer
		_ = writeRendezvous(&buf, helloMsg("same-uuid"))
		if c == a {
			buf.WriteString("ping")
		}
		if _, err := c.Write(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	_ = b.SetReadDeadline(time.Now().Add(5 * time.Second))
	got := make([]byte, 4)
	if _, err := io.ReadFull(b, got); err != nil || string(got) != "ping" {
		t.Fatalf("relay forwarded %q, %v", got, err)
	}
}

func helloMsg(uuid string) *protocol.RendezvousMessage {
	return &protocol.RendezvousMessage{RequestRelay: &protocol.RequestRelay{UUID: uuid}}
}

// ---------------------------------------------------------------------------
// Modo Amet (12/12/2026, Carlos Batista): so conecta com ficha do Amet; relay fechado.

const segredoAmetTeste = "segredo-de-teste-do-amet-com-32-caracteres!"

// hostOnline registra um host no servidor e espera ele ficar online.
func hostOnline(t *testing.T, ctx context.Context, sigAddr, srvPub, peerID string) chan *transport.FramedConn {
	t.Helper()
	hostID, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	conns := make(chan *transport.FramedConn, 2)
	med := rendezvous.NewMediator(rendezvous.Config{
		ID: peerID, UUID: []byte("uuid-" + peerID), Identity: hostID, RendezvousServer: sigAddr, ServerPublicKey: srvPub,
	}, func(fc *transport.FramedConn, secure bool) { conns <- fc })
	go func() { _ = med.Run(ctx) }()
	for !med.IsOnline() {
		select {
		case <-ctx.Done():
			t.Fatal("host never came online")
		case <-time.After(20 * time.Millisecond):
		}
	}
	return conns
}

func TestModoAmetExigeFichaDeUsoUnico(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	fichas, err := ametficha.NovoVerificador(segredoAmetTeste)
	if err != nil {
		t.Fatal(err)
	}
	sigAddr, _, srvID := startServerCom(t, ctx, fichas)
	const peerID = "555666777"
	hostConns := hostOnline(t, ctx, sigAddr, srvID.PublicKeyBase64(), peerID)
	cfg := rendezvous.Config{RendezvousServer: sigAddr, ServerPublicKey: srvID.PublicKeyBase64()}

	// Sem ficha (quem so sabe ID e senha, fora do Amet): recusado.
	if _, err := rendezvous.DialPeerViaRendezvous(ctx, cfg, peerID, true); err == nil {
		t.Fatal("conexao sem ficha do Amet deveria ser recusada")
	}
	// Ficha de outro computador: recusada.
	outro := cfg
	outro.Token = fichas.Gerar("111222333", time.Now().Add(time.Minute), strings.Repeat("b", 32))
	if _, err := rendezvous.DialPeerViaRendezvous(ctx, outro, peerID, true); err == nil {
		t.Fatal("ficha de outro ID deveria ser recusada")
	}

	cfg.Token = fichas.Gerar(peerID, time.Now().Add(time.Minute), strings.Repeat("a", 32))
	res, err := rendezvous.DialPeerViaRendezvous(ctx, cfg, peerID, true)
	if err != nil {
		t.Fatalf("conexao com ficha valida: %v", err)
	}
	defer res.Conn.Close()
	select {
	case hc := <-hostConns:
		defer hc.Close()
		if err := hc.SendBytes([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		if got, err := res.Conn.RecvBytes(); err != nil || string(got) != "ok" {
			t.Fatalf("viewer recv = %q, %v", got, err)
		}
	case <-ctx.Done():
		t.Fatal("host nao recebeu a sessao autorizada")
	}

	// Mesma ficha de novo (copiada/interceptada): recusada.
	if _, err := rendezvous.DialPeerViaRendezvous(ctx, cfg, peerID, true); err == nil {
		t.Fatal("ficha reaproveitada deveria ser recusada")
	}
}

func TestModoAmetRelayNaoJuntaUUIDInventado(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fichas, err := ametficha.NovoVerificador(segredoAmetTeste)
	if err != nil {
		t.Fatal(err)
	}
	_, relayAddr, _ := startServerCom(t, ctx, fichas)
	a, err := net.Dial("tcp", relayAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := writeRendezvous(a, helloMsg("uuid-inventado")); err != nil {
		t.Fatal(err)
	}
	_ = a.SetReadDeadline(time.Now().Add(3 * time.Second))
	// O relay fecha a conexao: leitura termina com EOF (e nao por tempo esgotado).
	if _, err := a.Read(make([]byte, 1)); err == nil {
		t.Fatal("relay deveria fechar UUID que a sinalizacao nao abriu")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("relay deixou a conexao pendurada em vez de recusar")
	}
}
