// Modo Amet do AmetDesk (pedido do Carlos Batista em 12/12/2026: acesso remoto so para usuarios
// logados no Amet, com as conexoes gerenciadas pelo servidor AWS do Amet).
//
// Ligado no build (-ldflags "-X godesk/internal/rendezvous.ModoAmet=1", scripts/build-release.ps1
// com GODESK_MODO_AMET=1). No modo Amet o app:
//   - registra o host so no servidor embutido no build (DefaultRendezvousServer = servidor do Amet),
//     ignorando servidor trocado nas configuracoes;
//   - nao aceita conexao direta pela rede (escuta so em 127.0.0.1) nem anuncia na LAN;
//   - entao toda sessao passa pelo servidor do Amet, que exige a ficha assinada pelo Amet.
//
// Autor: Carlos Batista - 12/12/2026
package rendezvous

// ModoAmet vale "1" no build do AmetDesk (string porque -ldflags -X so grava string).
var ModoAmet = ""

// SoAmet diz se este build e o AmetDesk em modo Amet.
func SoAmet() bool { return ModoAmet == "1" }
