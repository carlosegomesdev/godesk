package server

// 12/12/2026 Carlos Batista - limites do relay (custo de saida da EC2 do Amet): velocidade por
// sessao, teto de bytes por dia (UTC) somando as sessoes e, ja existente, sessoes simultaneas.
// 13/12/2026 Carlos Batista - teto por mes (UTC), pois o projeto piloto nao pode passar de 100 GB de
// saida por mes; o consumo vai para um arquivo no diretorio de dados e sobrevive a reinicios.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"sync"
	"time"
)

const (
	// relayPairTimeout is how long one side waits for the other to join.
	relayPairTimeout = 30 * time.Second
	maxRelayHello    = 4 * 1024
	// relayBufferSize e o pedaco copiado por vez; com limite de velocidade, a pausa vem depois de cada um.
	relayBufferSize = 64 * 1024
	formatoDia      = "2006-01-02"
	formatoMes      = "2006-01"
	// intervaloGravarUso: no pior caso (queda sem aviso) perde-se o consumo deste intervalo.
	intervaloGravarUso = 30 * time.Second
)

// LimitesRelay segura o trafego (e o custo) do relay. Zero = sem limite, como antes.
type LimitesRelay struct {
	BytesPorSegundo int64 // por sessao e por sentido
	BytesPorDia     int64 // somando todas as sessoes, dia em UTC; ao atingir, corta e recusa ate virar o dia
	BytesPorMes     int64 // somando todas as sessoes, mes em UTC; ao atingir, corta e recusa ate virar o mes
}

// usoRelay e o consumo gravado em disco (relay-uso.json) para o teto valer apos reiniciar.
type usoRelay struct {
	Dia      string `json:"dia"`
	BytesDia int64  `json:"bytes_dia"`
	Mes      string `json:"mes"`
	BytesMes int64  `json:"bytes_mes"`
}

// relay pairs two TCP connections that present the same UUID and pipes bytes between them.
type relay struct {
	maxPending  int
	maxSessions int
	logf        func(string, ...any)
	// soPermitidos (modo Amet): so UUIDs abertos pela sinalizacao, cada um por relayPairTimeout.
	soPermitidos bool
	permitidos   map[string]time.Time

	limites LimitesRelay
	agora   func() time.Time // relogio (trocado nos testes)

	mu       sync.Mutex
	pending  map[string]*pendingConn
	sessions int
	// Contadores dos tetos; gravados em arquivoUso (vazio = so memoria, como nos testes).
	diaAtual      string
	bytesHoje     int64
	avisouTeto    bool
	mesAtual      string
	bytesMes      int64
	avisouTetoMes bool
	arquivoUso    string
	usoSujo       bool // mudou desde a ultima gravacao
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
		agora:        time.Now,
	}
}

// consumir soma n bytes ao dia e ao mes; false quando um teto foi atingido (a sessao deve parar).
func (r *relay) consumir(n int64) bool {
	if r.limites.BytesPorDia <= 0 && r.limites.BytesPorMes <= 0 {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tetoAtingidoLocked() {
		return false
	}
	r.bytesHoje += n
	r.bytesMes += n
	r.usoSujo = true
	return true
}

// tetoAtingidoLocked diz se o teto do dia ou do mes acabou (avisa no log uma vez por periodo).
// Chamado com r.mu travado.
func (r *relay) tetoAtingidoLocked() bool {
	r.virarPeriodosLocked()
	atingiu := false
	if r.limites.BytesPorMes > 0 && r.bytesMes >= r.limites.BytesPorMes {
		atingiu = true
		if !r.avisouTetoMes {
			r.avisouTetoMes = true
			r.logf("[relay] teto mensal de %d bytes atingido: relay parado ate o dia 1 (UTC)", r.limites.BytesPorMes)
		}
	}
	if r.limites.BytesPorDia > 0 && r.bytesHoje >= r.limites.BytesPorDia {
		atingiu = true
		if !r.avisouTeto {
			r.avisouTeto = true
			r.logf("[relay] teto diario de %d bytes atingido: relay parado ate 00:00 UTC", r.limites.BytesPorDia)
		}
	}
	return atingiu
}

// virarPeriodosLocked zera os contadores quando muda o dia ou o mes (UTC). Chamado com r.mu travado.
func (r *relay) virarPeriodosLocked() {
	agora := r.agora().UTC()
	if hoje := agora.Format(formatoDia); hoje != r.diaAtual {
		r.diaAtual, r.bytesHoje, r.avisouTeto, r.usoSujo = hoje, 0, false, true
	}
	if mes := agora.Format(formatoMes); mes != r.mesAtual {
		r.mesAtual, r.bytesMes, r.avisouTetoMes, r.usoSujo = mes, 0, false, true
	}
}

// carregarUso le o consumo gravado. Arquivo ausente = comeca do zero; ilegivel = avisa e comeca do
// zero (o teto diario ainda segura o pior caso), para nao derrubar a sinalizacao junto.
func (r *relay) carregarUso(caminho string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.arquivoUso = caminho
	bruto, err := os.ReadFile(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var u usoRelay
	if err == nil {
		err = json.Unmarshal(bruto, &u)
	}
	if err != nil {
		r.logf("[relay] consumo gravado ilegivel (%v): contando do zero", err)
		return
	}
	r.diaAtual, r.bytesHoje, r.mesAtual, r.bytesMes = u.Dia, u.BytesDia, u.Mes, u.BytesMes
	r.virarPeriodosLocked() // dados de um dia/mes que ja passou sao zerados aqui
	r.logf("[relay] consumo carregado: hoje %d bytes, mes %d bytes", r.bytesHoje, r.bytesMes)
}

// gravarUso grava o consumo se mudou (arquivo temporario + rename: nunca fica pela metade).
func (r *relay) gravarUso() {
	r.mu.Lock()
	if r.arquivoUso == "" || !r.usoSujo {
		r.mu.Unlock()
		return
	}
	u := usoRelay{Dia: r.diaAtual, BytesDia: r.bytesHoje, Mes: r.mesAtual, BytesMes: r.bytesMes}
	caminho := r.arquivoUso
	r.usoSujo = false
	r.mu.Unlock()

	bruto, err := json.Marshal(u)
	if err == nil {
		tmp := caminho + ".tmp"
		if err = os.WriteFile(tmp, bruto, 0o600); err == nil {
			err = os.Rename(tmp, caminho)
		}
	}
	if err != nil {
		r.mu.Lock()
		r.usoSujo = true // tenta de novo na proxima rodada
		r.mu.Unlock()
		r.logf("[relay] falha ao gravar consumo: %v", err)
	}
}

// gravarUsoAte grava o consumo a cada intervalo e uma ultima vez ao desligar.
func (r *relay) gravarUsoAte(ctx context.Context, intervalo time.Duration) {
	t := time.NewTicker(intervalo)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			r.gravarUso()
			return
		case <-t.C:
			r.gravarUso()
		}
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
		if r.sessions >= r.maxSessions || r.tetoAtingidoLocked() {
			r.mu.Unlock()
			_ = conn.Close()
			_ = other.conn.Close()
			r.logf("[relay] limite de sessoes (%d) ou teto de trafego, recusado uuid=%s", r.maxSessions, uuid)
			return
		}
		r.sessions++
		r.mu.Unlock()
		r.logf("[relay] paired %s <-> %s (uuid=%s)", other.conn.RemoteAddr(), conn.RemoteAddr(), uuid)
		r.pipe(other.conn, conn)
		r.mu.Lock()
		r.sessions--
		r.mu.Unlock()
		r.gravarUso()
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
		r.copiar(dst, src)
		closeBoth()
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	<-done
}

// copiar repassa src -> dst respeitando a velocidade por sessao e os tetos de dia e mes.
// Termina quando um lado fecha, da erro ou um teto acaba.
func (r *relay) copiar(dst, src net.Conn) {
	buf := make([]byte, relayBufferSize)
	inicio := r.agora()
	var total int64
	for {
		n, errLeitura := src.Read(buf)
		if n > 0 {
			if !r.consumir(int64(n)) {
				r.mu.Lock()
				r.tetoAtingidoLocked() // registra o aviso uma vez
				r.mu.Unlock()
				return
			}
			if _, errEscrita := dst.Write(buf[:n]); errEscrita != nil {
				return
			}
			total += int64(n)
			if bps := r.limites.BytesPorSegundo; bps > 0 {
				// Tempo que "total" bytes deveriam levar; dorme a diferenca (float: GBs * 1e9 estouraria int64).
				deveria := time.Duration(float64(total) / float64(bps) * float64(time.Second))
				if espera := deveria - r.agora().Sub(inicio); espera > 0 {
					time.Sleep(espera)
				}
			}
		}
		if errLeitura != nil {
			return
		}
	}
}
