// Testes da ponte AmetDesk (amet.go): origem do Amet, protecao das rotas locais contra outros
// sites, senha descartavel no convite e token de janela de uso unico.
//
// Autor: Carlos Batista - 12/12/2026
package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"godesk/internal/host"
)

const (
	origemAmetTeste  = "https://amet.exemplo.com"
	origemOutroSite  = "https://site-malicioso.exemplo"
	enderecoAppTeste = "127.0.0.1:8080"
)

// servidorTeste monta o Server com o mesmo handler de producao (protegerOrigem + rotas).
func servidorTeste(t *testing.T, hostSrv *host.Server) (*Server, http.Handler, *[]string) {
	t.Helper()
	s := NewServer(enderecoAppTeste, hostSrv, nil, nil, nil)
	abertas := &[]string{}
	s.ConfigurarAmet([]string{origemAmetTeste + "/"}, func(fragmento string) { *abertas = append(*abertas, fragmento) })
	mux := http.NewServeMux()
	mux.HandleFunc("/api/host/password", s.handleHostPassword)
	s.registrarRotasAmet(mux)
	return s, s.protegerOrigem(mux), abertas
}

func pedido(metodo, caminho, origem, corpo string) *http.Request {
	r := httptest.NewRequest(metodo, "http://"+enderecoAppTeste+caminho, strings.NewReader(corpo))
	if origem != "" {
		r.Header.Set("Origin", origem)
	}
	if corpo != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func executar(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestProtegerOrigemBarraOutroSiteNasRotasLocais(t *testing.T) {
	_, h, _ := servidorTeste(t, nil)
	corpo := `{"fixedPassword":"invasor","passwordMode":"permanent"}`
	if w := executar(h, pedido(http.MethodPost, "/api/host/password", origemOutroSite, corpo)); w.Code != http.StatusForbidden {
		t.Fatalf("outro site trocando a senha: status %d, esperado 403", w.Code)
	}
	// Nem o Amet mexe na senha fixa: a ponte so libera as rotas /api/amet publicas.
	if w := executar(h, pedido(http.MethodPost, "/api/host/password", origemAmetTeste, corpo)); w.Code != http.StatusForbidden {
		t.Fatalf("Amet chamando rota interna: status %d, esperado 403", w.Code)
	}
	// A propria tela (mesma origem) passa pela protecao (aqui cai em "host inactive", 400).
	if w := executar(h, pedido(http.MethodPost, "/api/host/password", "http://"+enderecoAppTeste, corpo)); w.Code != http.StatusBadRequest {
		t.Fatalf("mesma origem: status %d, esperado 400 do handler", w.Code)
	}
}

func TestProtegerOrigemBarraDNSRebinding(t *testing.T) {
	_, h, _ := servidorTeste(t, nil)
	r := pedido(http.MethodGet, "/api/amet/status", "", "")
	r.Host = "ataque.exemplo:8080"
	if w := executar(h, r); w.Code != http.StatusForbidden {
		t.Fatalf("Host de outro dominio: status %d, esperado 403", w.Code)
	}
}

func TestStatusAmetSoParaOrigemDoAmetComCors(t *testing.T) {
	_, h, _ := servidorTeste(t, nil)
	pre := pedido(http.MethodOptions, "/api/amet/status", origemAmetTeste, "")
	w := executar(h, pre)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Private-Network") != "true" {
		t.Fatalf("preflight: status %d, PNA %q", w.Code, w.Header().Get("Access-Control-Allow-Private-Network"))
	}
	w = executar(h, pedido(http.MethodGet, "/api/amet/status", origemAmetTeste, ""))
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != origemAmetTeste {
		t.Fatalf("status do Amet: %d, allow-origin %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w := executar(h, pedido(http.MethodGet, "/api/amet/status", origemOutroSite, "")); w.Code != http.StatusForbidden {
		t.Fatalf("outro site no status: %d, esperado 403", w.Code)
	}
}

func TestConviteGeraSenhaNovaACadaPedido(t *testing.T) {
	hostSrv, err := host.NewServer(host.Config{ID: "123456789", Password: "antiga-1", PasswordMode: host.PasswordModeBoth, FPS: 5})
	if err != nil {
		t.Fatalf("host.NewServer: %v", err)
	}
	_, h, _ := servidorTeste(t, hostSrv)
	ler := func() map[string]string {
		w := executar(h, pedido(http.MethodPost, "/api/amet/convite", origemAmetTeste, "{}"))
		if w.Code != http.StatusOK {
			t.Fatalf("convite: status %d (%s)", w.Code, w.Body.String())
		}
		var r map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatalf("convite: JSON invalido: %v", err)
		}
		return r
	}
	primeiro, segundo := ler(), ler()
	if primeiro["id"] != "123456789" || primeiro["senha"] == "antiga-1" || primeiro["senha"] == segundo["senha"] {
		t.Fatalf("esperava ID do host e senha nova a cada convite: %v / %v", primeiro, segundo)
	}
	// POST sem JSON (formulario de outro site disfarcado) nao passa.
	r := pedido(http.MethodPost, "/api/amet/convite", origemAmetTeste, "")
	r.Header.Set("Content-Type", "text/plain")
	if w := executar(h, r); w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("convite sem JSON: status %d, esperado 415", w.Code)
	}
}

func TestConviteRecusaModoSoSenhaFixa(t *testing.T) {
	hostSrv, err := host.NewServer(host.Config{ID: "123456789", Password: "t", FixedPassword: "fixa-123", PasswordMode: host.PasswordModePermanent, FPS: 5})
	if err != nil {
		t.Fatalf("host.NewServer: %v", err)
	}
	_, h, _ := servidorTeste(t, hostSrv)
	if w := executar(h, pedido(http.MethodPost, "/api/amet/convite", origemAmetTeste, "{}")); w.Code != http.StatusConflict {
		t.Fatalf("modo so senha fixa: status %d, esperado 409", w.Code)
	}
	if hostSrv.PasswordSettings().Mode != host.PasswordModePermanent {
		t.Fatal("o convite nao pode trocar o modo de senha da pessoa")
	}
}

func TestAbrirJanelaEntregaSessaoUmaVez(t *testing.T) {
	s, h, abertas := servidorTeste(t, nil)
	w := executar(h, pedido(http.MethodPost, "/api/amet/abrir", origemAmetTeste, `{"id":"123 456 789","senha":"abc12345","nome":"Ana"}`))
	if w.Code != http.StatusOK || len(*abertas) != 1 || !strings.HasPrefix((*abertas)[0], "#amet=") {
		t.Fatalf("abrir: status %d, janelas %v", w.Code, *abertas)
	}
	token := strings.TrimPrefix((*abertas)[0], "#amet=")
	corpo := `{"token":"` + token + `"}`
	// Outro site (ou o proprio Amet) nao troca o token pelas credenciais: so a janela do app.
	if w := executar(h, pedido(http.MethodPost, "/api/amet/sessao", origemAmetTeste, corpo)); w.Code != http.StatusForbidden {
		t.Fatalf("sessao pela origem do Amet: status %d, esperado 403", w.Code)
	}
	w = executar(h, pedido(http.MethodPost, "/api/amet/sessao", "http://"+enderecoAppTeste, corpo))
	var sessao aberturaPendente
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &sessao) != nil || sessao.ID != "123456789" || sessao.Senha != "abc12345" {
		t.Fatalf("sessao: status %d, corpo %s", w.Code, w.Body.String())
	}
	if w := executar(h, pedido(http.MethodPost, "/api/amet/sessao", "http://"+enderecoAppTeste, corpo)); w.Code != http.StatusNotFound {
		t.Fatalf("token reaproveitado: status %d, esperado 404", w.Code)
	}
	// Token vence junto com o pedido do Amet.
	agora := time.Now()
	s.amet.agora = func() time.Time { return agora }
	s.amet.guardar(strings.Repeat("a", 32), aberturaPendente{ID: "123456789", Senha: "x"})
	agora = agora.Add(validadeAberturaAmet)
	if _, ok := s.amet.consumir(strings.Repeat("a", 32)); ok {
		t.Fatal("token vencido nao pode valer")
	}
}

func TestAbrirRecusaIDInvalido(t *testing.T) {
	_, h, abertas := servidorTeste(t, nil)
	if w := executar(h, pedido(http.MethodPost, "/api/amet/abrir", origemAmetTeste, `{"id":"abc","senha":"x"}`)); w.Code != http.StatusBadRequest || len(*abertas) != 0 {
		t.Fatalf("ID invalido: status %d, janelas %v", w.Code, *abertas)
	}
}
