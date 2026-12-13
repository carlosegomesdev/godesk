package server

// 12/12/2026 Carlos Batista - limites do relay (custo de saida da EC2 do Amet): teto diario corta e
// recusa ate virar o dia (UTC); velocidade por sessao segura o ritmo.

import (
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// relayDeTeste sobe um relay aberto (sem fichas) num listener local e devolve o endereco.
func relayDeTeste(t *testing.T, limites LimitesRelay, agora func() time.Time) (*relay, string) {
	t.Helper()
	r := newRelay(8, 8, t.Logf, false)
	r.limites = limites
	if agora != nil {
		r.agora = agora
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go r.handle(c)
		}
	}()
	return r, ln.Addr().String()
}

// parear abre as duas pontas com o mesmo UUID e espera o relay junta-las.
func parear(t *testing.T, addr, uuid string) (a, b net.Conn) {
	t.Helper()
	abrir := func() net.Conn {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		_ = writeRendezvous(&buf, helloMsg(uuid))
		if _, err := c.Write(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		return c
	}
	a = abrir()
	time.Sleep(50 * time.Millisecond) // a primeira ponta fica pendente antes da segunda chegar
	b = abrir()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	return a, b
}

// relogio e um relogio de teste que pode avancar.
type relogio struct {
	mu sync.Mutex
	t  time.Time
}

func (r *relogio) agora() time.Time        { r.mu.Lock(); defer r.mu.Unlock(); return r.t }
func (r *relogio) avancar(d time.Duration) { r.mu.Lock(); r.t = r.t.Add(d); r.mu.Unlock() }

func TestRelayTetoDiarioCortaERecusaAteVirarODia(t *testing.T) {
	const teto = 100 * 1024
	rel := &relogio{t: time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC)}
	_, addr := relayDeTeste(t, LimitesRelay{BytesPorDia: teto}, rel.agora)

	a, b := parear(t, addr, "sessao-1")
	// Escreve mais que o teto: o relay corta a sessao depois de passar ~teto bytes.
	go func() { _, _ = a.Write(make([]byte, 3*teto)) }()
	_ = b.SetReadDeadline(time.Now().Add(5 * time.Second))
	recebidos, err := io.Copy(io.Discard, b)
	if err != nil {
		t.Fatalf("a sessao deveria terminar fechada pelo relay, veio erro: %v", err)
	}
	if recebidos >= 3*teto || recebidos < teto/2 {
		t.Fatalf("recebidos %d bytes; esperava o corte perto do teto (%d)", recebidos, teto)
	}

	// Mesmo dia: sessao nova e recusada (as duas pontas sao fechadas sem repassar nada).
	c, d := parear(t, addr, "sessao-2")
	_, _ = c.Write([]byte("oi"))
	_ = d.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n, _ := io.Copy(io.Discard, d); n != 0 {
		t.Fatalf("teto atingido: o relay nao deveria repassar nada, repassou %d bytes", n)
	}

	// Virou o dia (UTC): volta a funcionar.
	rel.avancar(2 * time.Hour)
	e, f := parear(t, addr, "sessao-3")
	if _, err := e.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	_ = f.SetReadDeadline(time.Now().Add(3 * time.Second))
	got := make([]byte, 4)
	if _, err := io.ReadFull(f, got); err != nil || string(got) != "ping" {
		t.Fatalf("depois de virar o dia o relay deveria repassar, veio %q, %v", got, err)
	}
}

func TestRelayLimiteDeVelocidadePorSessao(t *testing.T) {
	const bps = 200 * 1024 // 200 KB/s
	_, addr := relayDeTeste(t, LimitesRelay{BytesPorSegundo: bps}, nil)
	a, b := parear(t, addr, "sessao-lenta")
	const total = bps / 2 // meio segundo de dados no ritmo do limite
	inicio := time.Now()
	go func() { _, _ = a.Write(make([]byte, total)) }()
	_ = b.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(b, make([]byte, total)); err != nil {
		t.Fatal(err)
	}
	// O ultimo pedaco de 64 KB chega sem esperar a pausa dele: o minimo e (total-64KB)/bps.
	minimo := time.Duration(float64(total-relayBufferSize) / bps * float64(time.Second))
	if decorrido := time.Since(inicio); decorrido < minimo {
		t.Fatalf("passou %d bytes em %v; com %d B/s deveria levar pelo menos %v", total, decorrido, bps, minimo)
	}
}

// 13/12/2026 Carlos Batista - teto mensal (piloto com 100 GB/mes de saida): corta, recusa ate o dia 1
// e o consumo sobrevive a reinicio do servidor (arquivo no diretorio de dados).
func TestRelayTetoMensalSobreviveAReinicioEVoltaNoDia1(t *testing.T) {
	const teto = 100 * 1024
	arquivo := filepath.Join(t.TempDir(), "relay-uso.json")
	rel := &relogio{t: time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)}

	// Primeiro servidor: consome o mes inteiro e grava ao fim da sessao.
	r1, addr1 := relayDeTeste(t, LimitesRelay{BytesPorMes: teto}, rel.agora)
	r1.carregarUso(arquivo)
	a, b := parear(t, addr1, "mes-1")
	go func() { _, _ = a.Write(make([]byte, 3*teto)) }()
	_ = b.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, _ := io.Copy(io.Discard, b); n >= 3*teto {
		t.Fatalf("o teto mensal deveria cortar a sessao, passaram %d bytes", n)
	}
	esperarArquivo(t, arquivo)

	// "Reinicio": servidor novo le o arquivo e continua recusando no mesmo mes.
	r2, addr2 := relayDeTeste(t, LimitesRelay{BytesPorMes: teto}, rel.agora)
	r2.carregarUso(arquivo)
	c, d := parear(t, addr2, "mes-2")
	_, _ = c.Write([]byte("oi"))
	_ = d.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n, _ := io.Copy(io.Discard, d); n != 0 {
		t.Fatalf("apos reiniciar o teto mensal ainda vale; repassou %d bytes", n)
	}

	// Virou o mes (UTC): volta a funcionar.
	rel.avancar(15 * time.Hour)
	e, f := parear(t, addr2, "mes-3")
	if _, err := e.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	_ = f.SetReadDeadline(time.Now().Add(3 * time.Second))
	got := make([]byte, 4)
	if _, err := io.ReadFull(f, got); err != nil || string(got) != "ping" {
		t.Fatalf("no dia 1 o relay deveria repassar, veio %q, %v", got, err)
	}
}

func TestRelayConsumoIlegivelComecaDoZero(t *testing.T) {
	arquivo := filepath.Join(t.TempDir(), "relay-uso.json")
	if err := os.WriteFile(arquivo, []byte("{quebrado"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newRelay(8, 8, t.Logf, false)
	r.limites = LimitesRelay{BytesPorMes: 10}
	r.carregarUso(arquivo)
	if !r.consumir(5) {
		t.Fatal("arquivo ilegivel deveria contar do zero, nao travar o relay")
	}
}

// esperarArquivo aguarda a gravacao feita ao fim da sessao (roda na goroutine do relay).
func esperarArquivo(t *testing.T, caminho string) {
	t.Helper()
	limite := time.Now().Add(3 * time.Second)
	for time.Now().Before(limite) {
		if _, err := os.Stat(caminho); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("consumo nao foi gravado em %s", caminho)
}
