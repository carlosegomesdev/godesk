// Command godesk-server runs the GoDesk signaling (rendezvous) and relay server,
// which lets GoDesk peers on different networks connect by ID.
//
//	godesk-server -data ./data
//
// Open TCP 21116, UDP 21116 and TCP 21117 on the firewall. On first start the
// server creates its Ed25519 key in the data directory and prints the public key:
// give it to clients with --key (or the "Chave pública" setting) so that viewers
// can verify the hosts' keys.
//
// Modo Amet (12/12/2026, Carlos Batista): com AMETDESK_SEGREDO no ambiente (minimo 32 caracteres,
// o mesmo do servidor do Amet), so conecta quem traz ficha assinada pelo Amet. Variavel de ambiente
// e nao flag: flag aparece na lista de processos do servidor.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"godesk/internal/ametficha"
	"godesk/internal/crypto"
	"godesk/internal/rendezvous"
	"godesk/internal/server"
)

func main() {
	var (
		port      = flag.Int("port", rendezvous.PortRendezvous, "Signaling port (UDP and TCP)")
		relayPort = flag.Int("relay-port", rendezvous.PortRelay, "Relay port (TCP)")
		relayHost = flag.String("relay-host", "", "Public relay host[:port] announced to peers (default: same host clients use for signaling)")
		dataDir   = flag.String("data", "data", "Directory for the server key and the peer registry")
		showKey   = flag.Bool("print-key", false, "Print the server public key and exit")
		// 12/12/2026 Carlos Batista - no servidor do Amet, segredo ausente nao pode virar servidor aberto.
		exigirAmet = flag.Bool("exigir-modo-amet", false, "Refuse to start without AMETDESK_SEGREDO (Amet mode only)")
		// 12/12/2026 Carlos Batista - custo de saida: limites do relay (0 = sem limite).
		maxSessoes = flag.Int("max-sessoes", 0, "Max simultaneous relay sessions (0 = default 512)")
		relayKbps  = flag.Int64("relay-kbps", 0, "Relay speed limit per session and direction, in kbit/s (0 = unlimited)")
		relayGBDia = flag.Float64("relay-gb-dia", 0, "Relay daily cap in GB (UTC day, all sessions); when reached, sessions stop until the next day (0 = unlimited)")
		// 13/12/2026 Carlos Batista - piloto com teto de 100 GB/mes de saida na EC2.
		// 13/12/2026 Carlos Batista - painel do Amet le o consumo sem acesso ao diretorio da chave.
		usoRelay   = flag.String("uso-relay", "", "File that keeps relay usage across restarts (default: relay-uso.json in the data dir)")
		relayGBMes = flag.Float64("relay-gb-mes", 0, "Relay monthly cap in GB (UTC month, all sessions, kept in the data dir across restarts); when reached, sessions stop until the 1st (0 = unlimited)")
	)
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatalf("create data dir: %v", err)
	}
	id, err := loadOrCreateKey(filepath.Join(*dataDir, "id_ed25519"))
	if err != nil {
		log.Fatalf("server key: %v", err)
	}
	if *showKey {
		fmt.Println(id.PublicKeyBase64())
		return
	}

	store, err := server.OpenStore(filepath.Join(*dataDir, "peers.json"))
	if err != nil {
		log.Fatalf("peer registry: %v", err)
	}

	fichas, err := verificadorAmet()
	if err != nil {
		log.Fatalf("modo Amet: %v", err)
	}
	if *exigirAmet && fichas == nil {
		log.Fatal("modo Amet exigido (-exigir-modo-amet) e AMETDESK_SEGREDO vazio: defina o segredo em infra/.env")
	}

	srv, err := server.New(server.Config{
		RendezvousAddr: fmt.Sprintf(":%d", *port),
		RelayAddr:      fmt.Sprintf(":%d", *relayPort),
		RelayHost:      *relayHost,
		Identity:       id,
		Store:          store,
		Fichas:         fichas,
		MaxSessions:    *maxSessoes,
		Limites:        limitesRelay(*relayKbps, *relayGBDia, *relayGBMes),
		// O consumo sobrevive a reinicios; -uso-relay tira o arquivo da pasta da chave.
		ArquivoUsoRelay: arquivoUsoRelay(*usoRelay, *dataDir),
	})
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("GoDesk server (protocol %s)", rendezvous.Version)
	log.Printf("Public key: %s", id.PublicKeyBase64())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

// limitesRelay converte as flags (kbit/s e GB) em bytes e registra o que vale.
func limitesRelay(kbps int64, gbDia, gbMes float64) server.LimitesRelay {
	const bitsPorByte, bytesPorGB = 8, 1e9
	l := server.LimitesRelay{}
	if kbps > 0 {
		l.BytesPorSegundo = kbps * 1000 / bitsPorByte
	}
	if gbDia > 0 {
		l.BytesPorDia = int64(gbDia * bytesPorGB)
	}
	if gbMes > 0 {
		l.BytesPorMes = int64(gbMes * bytesPorGB)
	}
	log.Printf("relay: velocidade por sessao %d kbit/s, teto diario %.1f GB, teto mensal %.1f GB (0 = sem limite)", kbps, gbDia, gbMes)
	return l
}

// arquivoUsoRelay escolhe onde gravar o consumo do relay; a pasta e criada se faltar.
func arquivoUsoRelay(flagUso, dataDir string) string {
	if flagUso == "" {
		return filepath.Join(dataDir, "relay-uso.json")
	}
	if err := os.MkdirAll(filepath.Dir(flagUso), 0o755); err != nil {
		log.Fatalf("pasta do consumo do relay: %v", err)
	}
	return flagUso
}

// verificadorAmet liga o modo Amet quando AMETDESK_SEGREDO existe (nil = servidor aberto).
func verificadorAmet() (*ametficha.Verificador, error) {
	segredo := os.Getenv("AMETDESK_SEGREDO")
	if segredo == "" {
		log.Printf("modo aberto: qualquer viewer com ID e senha conecta (defina AMETDESK_SEGREDO para o modo Amet)")
		return nil, nil
	}
	v, err := ametficha.NovoVerificador(segredo)
	if err != nil {
		return nil, err
	}
	log.Printf("modo Amet: so conexoes autorizadas pelo Amet (ficha de sessao) e relay fechado")
	return v, nil
}

func loadOrCreateKey(path string) (*crypto.Identity, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		return crypto.IdentityFromBase64(strings.TrimSpace(string(raw)))
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	id, err := crypto.GenerateIdentity()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(id.PrivateKeyBase64()+"\n"), 0o600); err != nil {
		return nil, err
	}
	log.Printf("created new server key at %s", path)
	return id, nil
}
