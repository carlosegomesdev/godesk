// Testes da ficha de sessao do Amet: vetor fixo igual ao do servidor do Amet (Node), uso unico,
// validade, outro ID e assinatura adulterada.
//
// Autor: Carlos Batista - 12/12/2026
package ametficha

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Mesmo vetor de escritorio-virtual/apps/servidor/test/ametdesk.test.ts: se um lado mudar o formato, os dois quebram.
const (
	segredoTeste = "ssssssssssssssssssssssssssssssssssssssss"
	fichaVetor   = "v1.123456789.1800000000.0123456789abcdef0123456789abcdef.Bnr4n0IafLScSqr9fcGeEbQ4JMrvMNEJGiBa9dYgbXA"
	idVetor      = "123456789"
	nonceVetor   = "0123456789abcdef0123456789abcdef"
)

var expiraVetor = time.Unix(1800000000, 0)

func verificadorEm(t *testing.T, agora time.Time) *Verificador {
	t.Helper()
	v, err := NovoVerificador(segredoTeste)
	if err != nil {
		t.Fatalf("NovoVerificador: %v", err)
	}
	v.agora = func() time.Time { return agora }
	return v
}

func TestVetorFixoIgualAoDoAmet(t *testing.T) {
	v := verificadorEm(t, expiraVetor.Add(-time.Minute))
	if got := v.Gerar(idVetor, expiraVetor, nonceVetor); got != fichaVetor {
		t.Fatalf("ficha diferente do vetor do Amet:\n got %s\nwant %s", got, fichaVetor)
	}
	if err := v.Validar(fichaVetor, idVetor); err != nil {
		t.Fatalf("vetor valido recusado: %v", err)
	}
	if err := v.Validar(fichaVetor, idVetor); !errors.Is(err, ErrFichaUsada) {
		t.Fatalf("segundo uso: %v, esperado ErrFichaUsada", err)
	}
}

func TestRecusas(t *testing.T) {
	agora := expiraVetor.Add(-time.Minute)
	casos := []struct {
		nome   string
		agora  time.Time
		ficha  string
		id     string
		espera error
	}{
		{"ausente", agora, "", idVetor, ErrFichaAusente},
		{"outro ID", agora, fichaVetor, "987654321", ErrFichaOutroID},
		{"vencida", expiraVetor, fichaVetor, idVetor, ErrFichaVencida},
		{"assinatura adulterada", agora, strings.Replace(fichaVetor, ".Bnr4", ".Cnr4", 1), idVetor, ErrFichaInvalida},
		{"ID trocado na ficha", agora, strings.Replace(fichaVetor, idVetor, "987654321", 1), "987654321", ErrFichaInvalida},
		{"validade longa demais", expiraVetor.Add(-ValidadeMaxima - time.Second), fichaVetor, idVetor, ErrFichaInvalida},
		{"formato", agora, "lixo", idVetor, ErrFichaInvalida},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if err := verificadorEm(t, c.agora).Validar(c.ficha, c.id); !errors.Is(err, c.espera) {
				t.Fatalf("Validar = %v, esperado %v", err, c.espera)
			}
		})
	}
}

func TestSegredoCurtoRecusado(t *testing.T) {
	if _, err := NovoVerificador("curto"); err == nil {
		t.Fatal("segredo curto deveria ser recusado")
	}
}
