// Package web - ponte AmetDesk (pedido do Carlos Batista em 12/12/2026).
//
// O escritorio virtual Amet oferece "Acesso remoto (AmetDesk)" no botao direito do avatar de um
// colega. Quem e chamado clica em Permitir no Amet; a pagina do Amet pede a este app uma senha
// temporaria NOVA (/api/amet/convite) e o servidor do Amet entrega ID + senha so para quem pediu.
// Do lado de quem pediu, a pagina do Amet manda este app abrir uma janela nova ja conectando
// (/api/amet/abrir). A janela busca as credenciais por um token de uso unico (/api/amet/sessao),
// para que a senha nao fique na linha de comando do navegador nem no historico.
//
// Seguranca: estas rotas so atendem as origens do Amet configuradas (CORS + conferencia do
// cabecalho Origin no servidor, porque um POST "simples" de outro site nem passa por preflight).
// protegerOrigem tambem fecha as demais rotas locais a outros sites (CSRF, WebSocket e DNS rebinding).
//
// Autor: Carlos Batista - 12/12/2026
package web

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"godesk/internal/host"
)

const (
	rotaAmetStatus  = "/api/amet/status"
	rotaAmetConvite = "/api/amet/convite"
	rotaAmetAbrir   = "/api/amet/abrir"
	rotaAmetSessao  = "/api/amet/sessao"

	// O Amet desiste do pedido em 60 s; a janela aberta tem o mesmo prazo para buscar a sessao.
	validadeAberturaAmet = 60 * time.Second
	// 16 bytes aleatorios (128 bits) = token impossivel de adivinhar; vira 32 caracteres hex.
	bytesTokenAbertura = 16
	// Corpo das rotas do Amet e pequeno (ID, senha e nome); limite evita abuso de memoria.
	maxCorpoAmet = 4 << 10
	// Nome do colega so aparece no titulo da janela.
	maxNomeAmet  = 80
	maxSenhaAmet = 64
	// Ficha do Amet: ~110 caracteres; 512 sobra e barra corpo absurdo.
	maxFichaAmet = 512
	// Preflight do navegador fica em cache por 10 min (menos OPTIONS a cada pedido).
	cacheCorsSegundos = "600"
)

// DefaultAmetOrigins sao as origens do Amet aceitas sem configuracao (instalador roda sem flags).
// Outras (ex.: ambiente de desenvolvimento) entram por --amet-origins.
var DefaultAmetOrigins = []string{"https://amet.18-220-85-247.sslip.io"}

// ID do GoDesk/AmetDesk: so digitos, mesma faixa aceita pela tela (looksLikePeerID em app.js).
var formatoIDPeer = regexp.MustCompile(`^\d{6,12}$`)

// Token da janela: exatamente o que gerarToken produz.
var formatoTokenAbertura = regexp.MustCompile(`^[a-f0-9]{32}$`)

type aberturaPendente struct {
	ID    string `json:"id"`
	Senha string `json:"senha"`
	Nome  string `json:"nome"`
	// Ficha: autorizacao assinada pelo servidor do Amet (internal/ametficha); o servidor de
	// conexoes em modo Amet so junta a sessao com ela.
	Ficha  string `json:"ficha"`
	expira time.Time
}

// ponteAmet guarda as origens aceitas e as aberturas de janela aguardando a tela buscar.
type ponteAmet struct {
	mu          sync.Mutex
	origens     map[string]bool
	pendentes   map[string]aberturaPendente
	abrirJanela func(fragmento string)
	agora       func() time.Time
}

func novaPonteAmet(origens []string) *ponteAmet {
	p := &ponteAmet{pendentes: map[string]aberturaPendente{}, agora: time.Now}
	p.definirOrigens(origens)
	return p
}

// normalizarOrigem deixa "HTTPS://Amet.Exemplo/" igual a "https://amet.exemplo" (como o navegador manda).
func normalizarOrigem(origem string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(origem)), "/")
}

func (p *ponteAmet) definirOrigens(origens []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.origens = map[string]bool{}
	for _, o := range origens {
		if n := normalizarOrigem(o); n != "" {
			p.origens[n] = true
		}
	}
}

func (p *ponteAmet) origemPermitida(origem string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.origens[normalizarOrigem(origem)]
}

// ConfigurarAmet define as origens do Amet e como abrir uma janela do app (fragmento "#amet=<token>").
// Chamado pelo main depois de NewServer (sem mudar a assinatura de NewServer).
func (s *Server) ConfigurarAmet(origens []string, abrirJanela func(fragmento string)) {
	s.amet.definirOrigens(origens)
	s.amet.mu.Lock()
	s.amet.abrirJanela = abrirJanela
	s.amet.mu.Unlock()
}

// registrarRotasAmet liga as rotas da ponte no mux do servidor local.
func (s *Server) registrarRotasAmet(mux *http.ServeMux) {
	mux.HandleFunc(rotaAmetStatus, s.handleAmetStatus)
	mux.HandleFunc(rotaAmetConvite, s.handleAmetConvite)
	mux.HandleFunc(rotaAmetAbrir, s.handleAmetAbrir)
	mux.HandleFunc(rotaAmetSessao, s.handleAmetSessao)
}

// rotaPublicaAmet: rotas chamadas pela pagina do Amet (outra origem). /api/amet/sessao NAO e:
// so a propria janela do app (mesma origem) busca as credenciais.
func rotaPublicaAmet(caminho string) bool {
	return caminho == rotaAmetStatus || caminho == rotaAmetConvite || caminho == rotaAmetAbrir
}

func hostLoopback(hostname string) bool {
	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

// hostPermitido barra DNS rebinding: com o app ouvindo so em loopback (padrao 127.0.0.1:8080), um
// pedido cujo Host e um dominio qualquer veio de um site que apontou o DNS para 127.0.0.1.
func hostPermitido(hostDoPedido, enderecoEscuta string) bool {
	escuta, _, err := net.SplitHostPort(enderecoEscuta)
	if err != nil || !hostLoopback(escuta) {
		// Quem escolheu ouvir em outra interface (--web-addr 0.0.0.0:...) assume o acesso pela rede.
		return true
	}
	nome := hostDoPedido
	if h, _, err := net.SplitHostPort(hostDoPedido); err == nil {
		nome = h
	}
	return hostLoopback(strings.Trim(nome, "[]"))
}

// mesmaOrigem: a origem do pedido e o proprio app (a tela embutida em http://127.0.0.1:8080).
func mesmaOrigem(origem, hostDoPedido string) bool {
	u, err := url.Parse(origem)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && strings.EqualFold(u.Host, hostDoPedido)
}

// protegerOrigem envolve todas as rotas: so a propria tela do app (mesma origem), clientes sem
// navegador (sem Origin) e, nas rotas publicas da ponte, o Amet. Antes de 12/12/2026 qualquer site
// aberto no navegador podia trocar a senha fixa (/api/host/password), desligar o app ou abrir o
// WebSocket do viewer, porque nada conferia a origem.
func (s *Server) protegerOrigem(proximo http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostPermitido(r.Host, s.addr) {
			log.Printf("[web] pedido recusado: Host %q nao e loopback (%s)", r.Host, r.URL.Path)
			http.Error(w, "host nao permitido", http.StatusForbidden)
			return
		}
		origem := r.Header.Get("Origin")
		if origem != "" && !mesmaOrigem(origem, r.Host) {
			if !rotaPublicaAmet(r.URL.Path) || !s.amet.origemPermitida(origem) {
				log.Printf("[web] pedido recusado: origem %q em %s", origem, r.URL.Path)
				http.Error(w, "origem nao permitida", http.StatusForbidden)
				return
			}
		}
		proximo.ServeHTTP(w, r)
	})
}

// cabecalhosCorsAmet libera a resposta so para a origem do Amet que pediu. Allow-Private-Network
// atende o preflight do Chrome para sites publicos chamando a rede local (Private Network Access).
// Devolve false (e ja respondeu) quando a origem nao e do Amet.
func (s *Server) cabecalhosCorsAmet(w http.ResponseWriter, r *http.Request) bool {
	origem := r.Header.Get("Origin")
	if !s.amet.origemPermitida(origem) {
		http.Error(w, "origem nao permitida", http.StatusForbidden)
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", origem)
	h.Set("Vary", "Origin")
	h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type")
	h.Set("Access-Control-Allow-Private-Network", "true")
	h.Set("Access-Control-Max-Age", cacheCorsSegundos)
	h.Set("Cache-Control", "no-store")
	return true
}

// prepararRotaAmet trata CORS, preflight e metodo; devolve false quando ja respondeu.
func (s *Server) prepararRotaAmet(w http.ResponseWriter, r *http.Request, metodo string) bool {
	if !s.cabecalhosCorsAmet(w, r) {
		return false
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return false
	}
	if r.Method != metodo {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	// JSON obrigatorio no POST: forca o preflight do navegador (defesa extra contra formulario de outro site).
	if metodo == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "content-type deve ser application/json", http.StatusUnsupportedMediaType)
		return false
	}
	return true
}

func responderJSON(w http.ResponseWriter, status int, corpo any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(corpo); err != nil {
		log.Printf("[web] falha ao responder JSON: %v", err)
	}
}

func responderErroAmet(w http.ResponseWriter, status int, mensagem string) {
	responderJSON(w, status, map[string]string{"erro": mensagem})
}

// handleAmetStatus: o Amet so quer saber se o app esta aberto neste computador (sem segredo).
func (s *Server) handleAmetStatus(w http.ResponseWriter, r *http.Request) {
	if !s.prepararRotaAmet(w, r, http.MethodGet) {
		return
	}
	responderJSON(w, http.StatusOK, map[string]any{"app": "AmetDesk", "hostAtivo": s.hostServer != nil})
}

// handleAmetConvite gera uma senha temporaria NOVA e devolve ID + senha. Senha nova a cada pedido:
// quem recebeu a anterior (pedido antigo) nao entra de novo sem outro Permitir no Amet.
func (s *Server) handleAmetConvite(w http.ResponseWriter, r *http.Request) {
	if !s.prepararRotaAmet(w, r, http.MethodPost) {
		return
	}
	if s.hostServer == nil {
		responderErroAmet(w, http.StatusServiceUnavailable, "O AmetDesk deste computador nao esta recebendo conexoes.")
		return
	}
	if s.hostServer.PasswordSettings().Mode == host.PasswordModePermanent {
		// Nao troca a configuracao da pessoa sozinho: so senha fixa nao aceita a senha descartavel.
		responderErroAmet(w, http.StatusConflict, "O AmetDesk deste computador aceita so a senha fixa. Em Configuracoes do AmetDesk, permita a senha temporaria.")
		return
	}
	ps, err := s.hostServer.UpdatePasswordSettings(nil, "", true)
	if err != nil {
		log.Printf("[web] amet: falha ao gerar senha temporaria: %v", err)
		responderErroAmet(w, http.StatusInternalServerError, "Nao foi possivel gerar a senha de acesso.")
		return
	}
	log.Printf("[web] amet: senha temporaria renovada para um pedido do Amet")
	responderJSON(w, http.StatusOK, map[string]string{"id": s.hostServer.Config().ID, "senha": ps.TemporaryPassword})
}

// lerCorpoAmet decodifica o JSON limitado a maxCorpoAmet.
func lerCorpoAmet(w http.ResponseWriter, r *http.Request, destino any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxCorpoAmet)
	if err := json.NewDecoder(r.Body).Decode(destino); err != nil {
		responderErroAmet(w, http.StatusBadRequest, "Pedido invalido.")
		return false
	}
	return true
}

func gerarToken() (string, error) {
	b := make([]byte, bytesTokenAbertura)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// handleAmetAbrir guarda ID + senha sob um token e abre uma janela nova do app em "#amet=<token>".
func (s *Server) handleAmetAbrir(w http.ResponseWriter, r *http.Request) {
	if !s.prepararRotaAmet(w, r, http.MethodPost) {
		return
	}
	var pedido aberturaPendente
	if !lerCorpoAmet(w, r, &pedido) {
		return
	}
	pedido.ID = strings.ReplaceAll(pedido.ID, " ", "")
	if !formatoIDPeer.MatchString(pedido.ID) || pedido.Senha == "" || len(pedido.Senha) > maxSenhaAmet || len(pedido.Nome) > maxNomeAmet || len(pedido.Ficha) > maxFichaAmet {
		responderErroAmet(w, http.StatusBadRequest, "ID ou senha de acesso invalidos.")
		return
	}
	s.amet.mu.Lock()
	abrir := s.amet.abrirJanela
	s.amet.mu.Unlock()
	if abrir == nil {
		responderErroAmet(w, http.StatusServiceUnavailable, "Este AmetDesk nao abre janelas (modo sem interface).")
		return
	}
	token, err := gerarToken()
	if err != nil {
		log.Printf("[web] amet: falha ao gerar token: %v", err)
		responderErroAmet(w, http.StatusInternalServerError, "Nao foi possivel abrir o acesso remoto.")
		return
	}
	s.amet.guardar(token, pedido)
	abrir("#amet=" + token)
	responderJSON(w, http.StatusOK, map[string]bool{"aberto": true})
}

// guardar registra a abertura e aproveita para jogar fora as vencidas.
func (p *ponteAmet) guardar(token string, a aberturaPendente) {
	p.mu.Lock()
	defer p.mu.Unlock()
	agora := p.agora()
	for t, pendente := range p.pendentes {
		if !agora.Before(pendente.expira) {
			delete(p.pendentes, t)
		}
	}
	a.expira = agora.Add(validadeAberturaAmet)
	p.pendentes[token] = a
}

// consumir devolve a abertura uma unica vez (token reaproveitado ou vencido nao vale).
func (p *ponteAmet) consumir(token string) (aberturaPendente, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.pendentes[token]
	delete(p.pendentes, token)
	if !ok || !p.agora().Before(a.expira) {
		return aberturaPendente{}, false
	}
	return a, true
}

// handleAmetSessao: a janela aberta (mesma origem; protegerOrigem barra as outras) troca o token
// pelas credenciais e conecta.
func (s *Server) handleAmetSessao(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var pedido struct {
		Token string `json:"token"`
	}
	if !lerCorpoAmet(w, r, &pedido) {
		return
	}
	if !formatoTokenAbertura.MatchString(pedido.Token) {
		responderErroAmet(w, http.StatusBadRequest, "Pedido invalido.")
		return
	}
	a, ok := s.amet.consumir(pedido.Token)
	if !ok {
		responderErroAmet(w, http.StatusNotFound, "O pedido de acesso venceu. Peca acesso de novo pelo Amet.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	responderJSON(w, http.StatusOK, a)
}
