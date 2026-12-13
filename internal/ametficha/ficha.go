// Package ametficha valida a ficha de sessao do Amet (pedido do Carlos Batista em 12/12/2026:
// "acesso remoto apenas para usuarios logados, gerenciado pelo servidor AWS do Amet").
//
// Quando alguem clica em Permitir no Amet, o servidor do Amet (Node) assina uma ficha para o ID do
// AmetDesk que vai ser acessado e a entrega so para quem pediu (usuario logado). O servidor de
// sinalizacao em modo Amet so junta host e viewer se a ficha for valida, for daquele ID, nao tiver
// vencido e ainda nao tiver sido usada. O formato precisa ser identico ao de
// escritorio-virtual/apps/servidor/src/ametdesk-ficha.ts:
//
//	v1.<idPeer>.<expiraUnix>.<nonceHex32>.<hmacBase64url>
//	hmac = HMAC-SHA256(segredo, "v1.<idPeer>.<expiraUnix>.<nonceHex32>")
//
// Autor: Carlos Batista - 12/12/2026
package ametficha

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	versaoFicha = "v1"
	// Segredo curto seria adivinhavel; 32 bytes = mesma forca da chave do HMAC-SHA256.
	TamanhoMinimoSegredo = 32
	// Validade maxima aceita mesmo que o Amet assine mais longa (relogio adiantado ou erro de configuracao).
	ValidadeMaxima = 5 * time.Minute
	partesFicha    = 5
)

var (
	formatoNonce = regexp.MustCompile(`^[a-f0-9]{32}$`)
	formatoID    = regexp.MustCompile(`^[0-9A-Za-z_-]{1,64}$`)

	ErrFichaAusente  = errors.New("ficha do Amet ausente")
	ErrFichaInvalida = errors.New("ficha do Amet invalida")
	ErrFichaVencida  = errors.New("ficha do Amet vencida")
	ErrFichaUsada    = errors.New("ficha do Amet ja usada")
	ErrFichaOutroID  = errors.New("ficha do Amet e de outro computador")
)

// Verificador confere fichas e lembra das usadas ate vencerem (uso unico).
type Verificador struct {
	segredo []byte
	agora   func() time.Time

	mu     sync.Mutex
	usadas map[string]time.Time
}

// NovoVerificador exige segredo de pelo menos TamanhoMinimoSegredo bytes.
func NovoVerificador(segredo string) (*Verificador, error) {
	if len(segredo) < TamanhoMinimoSegredo {
		return nil, errors.New("segredo do Amet curto demais (minimo 32 caracteres)")
	}
	return &Verificador{segredo: []byte(segredo), agora: time.Now, usadas: map[string]time.Time{}}, nil
}

// assinar calcula o HMAC da parte publica (mesma conta do servidor do Amet).
func (v *Verificador) assinar(publico string) string {
	mac := hmac.New(sha256.New, v.segredo)
	mac.Write([]byte(publico))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Gerar monta uma ficha (usado nos testes e por ferramentas de diagnostico; quem gera em producao e o Amet).
func (v *Verificador) Gerar(idPeer string, expira time.Time, nonce string) string {
	publico := strings.Join([]string{versaoFicha, idPeer, strconv.FormatInt(expira.Unix(), 10), nonce}, ".")
	return publico + "." + v.assinar(publico)
}

// Validar confere a ficha para idPeer e a marca como usada.
func (v *Verificador) Validar(ficha, idPeer string) error {
	if ficha == "" {
		return ErrFichaAusente
	}
	partes := strings.Split(ficha, ".")
	if len(partes) != partesFicha || partes[0] != versaoFicha || !formatoID.MatchString(partes[1]) || !formatoNonce.MatchString(partes[3]) {
		return ErrFichaInvalida
	}
	expiraUnix, err := strconv.ParseInt(partes[2], 10, 64)
	if err != nil {
		return ErrFichaInvalida
	}
	publico := strings.Join(partes[:4], ".")
	// Comparacao em tempo constante: nao vaza quantos bytes do HMAC acertaram.
	if !hmac.Equal([]byte(v.assinar(publico)), []byte(partes[4])) {
		return ErrFichaInvalida
	}
	if partes[1] != idPeer {
		return ErrFichaOutroID
	}
	agora := v.agora()
	expira := time.Unix(expiraUnix, 0)
	if !agora.Before(expira) {
		return ErrFichaVencida
	}
	if expira.Sub(agora) > ValidadeMaxima {
		return ErrFichaInvalida
	}
	return v.marcarUsada(partes[3], expira, agora)
}

// marcarUsada guarda o nonce ate a ficha vencer; depois disso a propria validade ja recusa.
func (v *Verificador) marcarUsada(nonce string, expira, agora time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for n, venc := range v.usadas {
		if !agora.Before(venc) {
			delete(v.usadas, n)
		}
	}
	if _, usada := v.usadas[nonce]; usada {
		return ErrFichaUsada
	}
	v.usadas[nonce] = expira
	return nil
}
