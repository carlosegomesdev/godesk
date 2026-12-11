# Arquitetura Técnica do GoDesk

> **Autor:** Carlos Batista

Este documento descreve a arquitetura de software, o protocolo binário de rede, o modelo de segurança e a organização de pacotes do **GoDesk**, implementado em **Go** puro sem dependências CGO.

---

## 1. Camadas da Arquitetura

| Camada | Pacote | Responsabilidade |
|---|---|---|
| **Transporte & Framing** | `internal/transport` | Framing binário de comprimento variável (1–4 bytes LE) e canal cifrado `XSalsa20-Poly1305` |
| **Criptografia & Identidade** | `internal/crypto` | Chaves **Ed25519**, troca efêmera **Curve25519 (`NaCl Box`)** e challenge-response **SHA-256** com salt |
| **Protocolo de Mensagens** | `internal/protocol` | Codec Protobuf v3 zero-dependência para sinalização e eventos de sessão |
| **Sinalização, Relay & LAN** | `internal/rendezvous`, `internal/lan` | Registro por Peer ID, pareamento via relay (TCP 21117), acesso direto (TCP 21118) e descoberta LAN (UDP 21119) |
| **Captura de Tela** | `internal/capture` | Backends nativos para Windows (Win32 GDI + Per-Monitor DPI V2 + reuso de buffer RGBA), macOS (`screencapture`) e Linux (Wayland/X11) |
| **Injeção de Entrada** | `internal/input` | Simulação de mouse e teclado no Windows (Win32 `SendInput` com ABI dedicada `x64`/`x86`), macOS (`cliclick`/`osascript`) e Linux (`xdotool`) |
| **Clipboard & Arquivos** | `internal/clipboard`, `internal/fs` | Sincronização de área de transferência por plataforma e transferência de arquivos em blocos de 128 KiB |
| **Host & Viewer** | `internal/host`, `internal/viewer` | Controle de sessões concorrentes, permissões granulares, ajuste dinâmico de FPS/qualidade, chat e RTT |
| **Auto-Updater & Instalador** | `internal/updater`, `cmd/godesk-setup` | Verificação de releases no GitHub com validação SHA-256, substituição atômica com retry e instalador Windows nativo |
| **Interface Desktop** | `internal/web` | UI embutida (`//go:embed`) sobre HTTP + WebSocket RFC 6455 com decodificação GPU WebCodecs (`VP8`/`VP9`/`H.264`/`AV1`) e JPEG |

---

## 2. Portas de Rede Padrão

| Porta | Protocolo | Finalidade |
|---|---|---|
| **21115** | TCP | Detecção de tipo de NAT |
| **21116** | UDP / TCP | Registro de Peer ID, heartbeat e coordenação de conexão |
| **21117** | TCP | Servidor Relay — pareia túneis TCP por UUID v4 |
| **21118** | TCP | Conexão direta peer-to-peer |
| **21119** | UDP | Descoberta automática de dispositivos na LAN |

---

## 3. Framing Binário (`BytesCodec`)

Cada quadro transporta seu comprimento em **1 a 4 bytes little-endian**, utilizando os **2 bits menos significativos** do primeiro byte como indicador de largura do cabeçalho:

```text
tag = b0 & 0x03:
  0x00 -> 1 byte:  len = uint32(b0) >> 2                    (0 .. 63 bytes)
  0x01 -> 2 bytes: len = uint32(LE16(b0..b1)) >> 2          (64 .. 16.383 bytes)
  0x02 -> 3 bytes: len = uint32(b0 | b1<<8 | b2<<16) >> 2   (16.384 .. 4.194.303 bytes)
  0x03 -> 4 bytes: len = uint32(LE32(b0..b3)) >> 2          (4.194.304 .. 1.073.741.823 bytes)
```

Antes da conclusão da autenticação, o tamanho máximo de pacote é limitado a `128 KiB` para mitigar consumo abusivo de memória.

---

## 4. Criptografia e Autenticação

1. **Estabelecimento de Canal Seguro (Ed25519 + NaCl Box)**:
   - O Host gera um par efêmero Curve25519, assina `IdPk` com sua chave Ed25519 persistente e envia `SignedId`.
   - O Viewer valida a assinatura, gera um par efêmero Curve25519 e uma chave simétrica de 32 bytes, encapsula a chave com `nacl/box` e envia `PublicKey`.
   - Todo o tráfego subsequente é cifrado com `XSalsa20-Poly1305` (`nacl/secretbox`) usando nonces `LE64` estritamente monotônicos por direção.
2. **Autenticação por Senha (Challenge-Response com Salt)**:
   - O Host envia `Hash { salt, challenge }`.
   - O Viewer deriva `h1 = SHA256(password || salt)` e `h2 = SHA256(h1 || challenge)` em `LoginRequest.password`.
   - O Host valida via `subtle.ConstantTimeCompare` contra a senha temporária e/ou fixa conforme a política ativa (`both`, `permanent`, `temporary`).

---

## 5. Estrutura de Diretórios

```text
godesk/
├── .github/workflows/release.yml  # CI/CD multiplataforma (testes, builds e GitHub Release)
├── VERSION                        # Versão SemVer fonte da verdade
├── assets/                        # Identidade visual (logo.png, logo.svg, godesk.ico)
├── cmd/
│   ├── godesk/                    # Aplicação principal (Host + Viewer + UI + Auto-Updater)
│   └── godesk-setup/              # Instalador Windows nativo (x64/x86) com payload embutido
├── docs/ARCHITECTURE.md           # Documentação arquitetural
├── protos/rendezvous.proto        # Schema Protobuf de referência
├── scripts/                       # Automação local de build e release
└── internal/
    ├── capture/                   # Captura multiplataforma (Windows, macOS, Linux)
    ├── clipboard/                 # Área de transferência multiplataforma
    ├── crypto/                    # Ed25519, NaCl Box/SecretBox e autenticação SHA-256
    ├── fs/                        # Transferência de arquivos (blocos de 128 KiB)
    ├── host/                      # Servidor de sessões remotas
    ├── input/                     # Injeção de mouse e teclado (Win32 x64/x86, macOS, Linux)
    ├── lan/                       # Descoberta de peers na rede local (UDP 21119)
    ├── protocol/                  # Serialização Protobuf v3 nativa
    ├── rendezvous/                # Cliente de sinalização e relay
    ├── transport/                 # Framing binário e transporte cifrado
    ├── updater/                   # Auto-updater com verificação SHA-256 e troca atômica
    ├── viewer/                    # Cliente de controle remoto
    └── web/                       # Servidor HTTP/WebSocket local e UI desktop embutida
```
