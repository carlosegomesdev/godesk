# Arquitetura Técnica do GoDesk

Este documento descreve a arquitetura interna, o protocolo de rede e o modelo de segurança do **GoDesk**, escrito em **Go** puro sem dependências CGO.

---

## 1. Visão Geral das Camadas

| Camada | Pacote GoDesk | Responsabilidade |
|---|---|---|
| **Transporte & Framing** | `internal/transport` (`codec.go`, `stream.go`) | Framing binário de comprimento variável (1–4 bytes LE) e criptografia de fluxo NaCl (`XSalsa20-Poly1305`) |
| **Criptografia & Identidade** | `internal/crypto` (`crypto.go`) | Identidade Ed25519 (`SignedId`), troca de chave efêmera X25519 (`NaCl Box`) e autenticação SHA-256 com salt |
| **Protocolo de Mensagens** | `internal/protocol` (`wire.go`, `message.go`, `rendezvous.go`) | Serialização Protobuf v3 em Go puro para sinalização e sessão |
| **Sinalização / Relay / LAN** | `internal/rendezvous`, `internal/lan` | Registro automático por ID, pareamento via relay (TCP 21117), acesso direto (TCP 21118) e descoberta LAN (UDP 21119) |
| **Captura de Tela & Vídeo** | `internal/capture` | Captura multi-monitor Windows (Win32 GDI + Per-Monitor DPI V2), skip de frames estáticos e encoding JPEG |
| **Injeção de Input** | `internal/input` | Simulação de mouse (absoluto/relativo/scroll) e teclado (`ControlKey`, `Unicode`, `Seq`) via Win32 `SendInput` |
| **Clipboard & Arquivos** | `internal/clipboard`, `internal/fs` | Sincronização de área de transferência e transferência de arquivos em blocos de 128 KiB |
| **Sessão Host & Viewer** | `internal/host`, `internal/viewer` | Máquina de estados da sessão, permissões configuráveis, qualidade dinâmica, chat e RTT |
| **Auto-Updater & Setup** | `internal/updater`, `cmd/godesk-setup` | Verificação de releases no GitHub com SHA-256, substituição atômica do binário e instalador Windows nativo |
| **Interface Desktop** | `internal/web` | UI desktop embutida (`//go:embed`) sobre HTTP + WebSocket RFC 6455 com decodificação GPU WebCodecs (`VP8`/`VP9`/`H.264`/`AV1`) e JPEG |

---

## 2. Portas de Rede Padrão

| Porta | Protocolo | Uso |
|---|---|---|
| **21115** | TCP | Teste de tipo de NAT |
| **21116** | UDP & TCP | Registro de peer por ID, heartbeat e coordenação de conexão |
| **21117** | TCP | Servidor Relay — pareia duas conexões TCP através de UUID v4 |
| **21118** | TCP | Conexão direta peer-to-peer (Direct Server) |
| **21119** | UDP | Descoberta automática de peers na rede local (LAN) |

---

## 3. Framing Binário (`BytesCodec`)

O comprimento do payload é codificado em **1 a 4 bytes little-endian**, usando os **2 bits menos significativos** do primeiro byte para indicar o tamanho do cabeçalho:

```text
tag = b0 & 0x03:
  0x00 -> 1 byte:  len = uint32(b0) >> 2                    (0 .. 63 bytes)
  0x01 -> 2 bytes: len = uint32(LE16(b0..b1)) >> 2          (64 .. 16.383 bytes)
  0x02 -> 3 bytes: len = uint32(b0 | b1<<8 | b2<<16) >> 2   (16.384 .. 4.194.303 bytes)
  0x03 -> 4 bytes: len = uint32(LE32(b0..b3)) >> 2          (4.194.304 .. 1.073.741.823 bytes)
```

Antes da autenticação, o limite máximo de pacote é restrito a `128 KiB` para prevenir exaustão de memória.

---

## 4. Criptografia e Autenticação

1. **Troca de Chaves (Ed25519 + NaCl Box)**:
   - O Host gera um par efêmero Curve25519, assina `IdPk` com sua chave Ed25519 e envia `SignedId`.
   - O Viewer verifica a assinatura, gera um par efêmero Curve25519 + chave simétrica de 32 bytes, sela com `nacl/box` (nonce zero de 24 bytes) e envia `PublicKey`.
   - Todos os frames seguintes passam a ser cifrados com `XSalsa20-Poly1305` (`nacl/secretbox`) com nonces `LE64` monotônicos por direção.
2. **Autenticação por Senha (Salted Challenge-Response)**:
   - Host envia `Hash { salt, challenge }`.
   - Viewer calcula `h1 = SHA256(password || salt)` e `h2 = SHA256(h1 || challenge)` e envia em `LoginRequest.password`.
   - Host valida em tempo constante (`subtle.ConstantTimeCompare`) contra a senha fixa e/ou temporária conforme o modo configurado (`both`, `permanent`, `temporary`).

---

## 5. Estrutura do Projeto

```text
godesk/
├── .github/workflows/release.yml  # CI/CD: testes, build GoDesk.exe + GoDesk-Setup.exe e GitHub Release
├── VERSION                        # Versão SemVer fonte da verdade
├── assets/                        # Logo oficial (logo.png, logo.svg, godesk.ico)
├── cmd/
│   ├── godesk/                    # Binário principal (Host + Viewer + App UI + Auto-Updater)
│   └── godesk-setup/              # Instalador Windows nativo com payload embutido
├── docs/ARCHITECTURE.md           # Documentação técnica
├── protos/rendezvous.proto        # Schema Protobuf de referência
├── scripts/                       # build-release.ps1 e release.ps1
└── internal/
    ├── capture/                   # Captura de tela (Win32 GDI + Per-Monitor DPI V2)
    ├── clipboard/                 # Clipboard nativo Windows
    ├── crypto/                    # Ed25519, NaCl Box/SecretBox, SHA-256 auth
    ├── fs/                        # Transferência de arquivos (blocos de 128 KiB)
    ├── host/                      # Servidor de sessões remotas
    ├── input/                     # Injeção de mouse/teclado (Win32 SendInput)
    ├── lan/                       # Descoberta LAN (UDP 21119)
    ├── protocol/                  # Codec Protobuf v3 + mensagens de sessão/sinalização
    ├── rendezvous/                # Cliente de sinalização/relay + AddrMangle
    ├── transport/                 # Framing BytesCodec + FramedConn
    ├── updater/                   # Auto-updater via GitHub Releases + SHA-256
    ├── viewer/                    # Cliente de sessão remota
    └── web/                       # HTTP + WebSocket RFC 6455 + UI Desktop embutida
```
