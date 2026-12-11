# Engenharia Reversa do RustDesk e Arquitetura do GoDesk

Este documento apresenta a análise de engenharia reversa do código-fonte do **RustDesk (v1.5.5)** presente neste repositório e define a arquitetura do **GoDesk**, sua reescrita idiomática em **Go** com compatibilidade de protocolo de rede.

---

## 1. Visão Geral da Arquitetura do RustDesk

O RustDesk original é estruturado em camadas fortemente acopladas a crates Rust nativas e a uma interface Flutter:

| Camada | Local no RustDesk | Responsabilidade | Equivalente no GoDesk |
|---|---|---|---|
| **Transporte & Framing** | `libs/hbb_common` (`bytes_codec.rs`, `tcp.rs`, `udp.rs`) | Framing binário de comprimento variável (1–4 bytes LE) e criptografia de fluxo NaCl (`XSalsa20-Poly1305`) | `internal/transport` (`codec.go`, `stream.go`) |
| **Criptografia & Identidade** | `src/common.rs`, `src/server.rs`, `src/client.rs` | Assinatura Ed25519 (`SignedId`), troca de chave efêmera X25519 (`NaCl Box`), autenticação SHA-256 salted challenge | `internal/crypto` (`crypto.go`, `auth.go`) |
| **Protocolo de Mensagens** | `libs/base/protos/message.proto`, `hbb_common/protos/rendezvous.proto` | Serialização Protobuf v3 para sinalização (`RendezvousMessage`) e sessão (`Message`) | `internal/protocol` (`wire.go`, `message.go`, `rendezvous.go`) |
| **Sinalização / NAT / Relay** | `src/rendezvous_mediator.rs`, `src/client.rs` | Registro em `hbbs` (UDP/TCP 21116), hole punching, relay via `hbbr` (TCP 21117) e conexão direta (TCP 21118) | `internal/rendezvous` (`client.go`, `relay.go`, `addrmangle.go`) |
| **Captura de Tela & Vídeo** | `libs/scrap/`, `src/server/video_service.rs` | Captura DXGI/GDI/X11/Wayland/ScreenCaptureKit + encoding VP8/VP9/AV1/H.264/H.265/RGB | `internal/capture` (`capture.go`, `capture_windows.go`, `capture_other.go`) |
| **Injeção de Input** | `libs/enigo/`, `src/server/input_service.rs`, `src/common.rs` | Simulação de mouse (máscara de 3 bits de tipo + bits de botão) e teclado (`ControlKey`, scancode, unicode, seq) | `internal/input` (`input.go`, `input_windows.go`, `input_other.go`) |
| **Transferência de Arquivos** | `libs/base/src/fs.rs` | Listagem de diretórios/drives, download/upload em blocos (com compressão Zstd/Zlib), criar/remover/renomear | `internal/fs` (`fs.go`) |
| **Sessão Host & Cliente** | `src/server/connection.rs`, `src/client.rs` | Máquina de estados da sessão, permissões, chat, delay/QoS, multiplexação de serviços | `internal/host`, `internal/viewer` |
| **Interface Gráfica (UI)** | `flutter/` + `src/flutter_ffi.rs` | UI desktop/mobile via Flutter Rust Bridge | `internal/web` (UI Web HTML5 embutida via `//go:embed` + WebSocket RFC 6455) |

---

## 2. Portas de Rede Padrão

| Porta | Protocolo | Serviço | Uso |
|---|---|---|---|
| **21115** | TCP | `hbbs` | Teste de tipo de NAT (`TestNatRequest` / `TestNatResponse`) |
| **21116** | UDP & TCP | `hbbs` | Registro de peer (`RegisterPeer`, `RegisterPk`), heartbeat, coordenação de hole punching (`PunchHole*`) e solicitação de relay (`RequestRelay`) |
| **21117** | TCP | `hbbr` | Servidor Relay — pareia duas conexões TCP através de um `uuid` v4 |
| **21118** | TCP | Host (Direct Server) | Conexão direta peer-to-peer sem servidor intermediário (`direct_server` em `src/rendezvous_mediator.rs`) |

---

## 3. Protocolo de Framing Binário (`BytesCodec`)

O RustDesk **não** usa prefixo fixo de 4 bytes big-endian. Em vez disso, o `hbb_common::bytes_codec::BytesCodec` codifica o comprimento do payload em **1 a 4 bytes little-endian**, usando os **2 bits menos significativos** do primeiro byte para indicar quantos bytes formam o cabeçalho:

```
Bits 0..1 (tag = b0 & 0x03):
  0x00 -> cabeçalho de 1 byte:  len = uint32(b0) >> 2                            (0 .. 63 bytes, 0x3F)
  0x01 -> cabeçalho de 2 bytes: len = uint32(LE16(b0..b1)) >> 2                  (64 .. 16.383 bytes, 0x3FFF)
  0x02 -> cabeçalho de 3 bytes: len = uint32(b0 | b1<<8 | b2<<16) >> 2           (16.384 .. 4.194.303 bytes, 0x3FFFFF)
  0x03 -> cabeçalho de 4 bytes: len = uint32(LE32(b0..b3)) >> 2                  (4.194.304 .. 1.073.741.823 bytes, 0x3FFFFFFF)
```

> **Proteção contra CVE-2026-73108:** O GoDesk impõe limites rígidos de tamanho de pacote (`MaxUnauthorizedPacket = 64 KiB` antes da autenticação e `MaxPacketSize = 32 MiB` após autenticado) e nunca realiza pré-alocação especulativa sem validar limites.

---

## 4. Criptografia e Handshake de Sessão

Extraído diretamente de `src/server.rs` (`identity_handshake`), `src/client.rs` (`secure_connection`), `src/common.rs` (`decode_id_pk_dtls`, `create_symmetric_key_msg`) e `src/server/connection.rs` (`validate_password_plain`, `verify_h1`):

### 4.1. Fase 1: Troca de Chaves e Criptografia de Transporte (NaCl)

Quando o canal é seguro (`secure = true`, padrão em conexões via rendezvous/relay e opcional em conexão direta no GoDesk):

```mermaid
sequenceDiagram
    participant Host as Host (Controlado)
    participant Viewer as Viewer (Controlador)

    Note over Host: Gera par efêmero Curve25519 (host_pk_b, host_sk_b)
    Note over Host: Monta IdPk{id, pk: host_pk_b, kx_version}
    Note over Host: Assina com Ed25519: sig || proto(IdPk)
    Host->>Viewer: Message{ SignedId{ id: signed_bytes } }

    Note over Viewer: Verifica assinatura Ed25519 com pk do peer (recebida de hbbs ou confiável)
    Note over Viewer: Gera par efêmero Curve25519 (cli_pk_b, cli_sk_b)
    Note over Viewer: Gera chave simétrica K (32 bytes)
    Note over Viewer: sealed = NaClBox.Seal(K, nonce=0^24, host_pk_b, cli_sk_b)
    Viewer->>Host: Message{ PublicKey{ asymmetric_value: cli_pk_b, symmetric_value: sealed, kx_version } }

    Note over Host: K = NaClBox.Open(sealed, nonce=0^24, cli_pk_b, host_sk_b)
    Note over Host,Viewer: A partir deste ponto, todos os frames são criptografados com XSalsa20-Poly1305 (NaCl SecretBox)
```

- **Nonces de fluxo (`Encrypt`):** Cada direção mantém um contador `uint64` monotônico (`sendSeq` / `recvSeq`, iniciando em 1 para cada frame enviado/recebido). O nonce de 24 bytes da `secretbox` coloca `seq` em **little-endian nos primeiros 8 bytes** (`nonce[0..8] = LE64(seq)`, bytes `8..24 = 0`).
- **Compatibilidade v0 e v1 (`kx_version`):** Suporta tanto `kx_version = 0` (mesma chave simétrica com nonces independentes por direção) quanto `kx_version = 1` (derivação de chaves direcionais separadas via SHA-256 sobre o transcrito do handshake).

### 4.2. Fase 2: Autenticação por Senha (Salted Challenge-Response)

Após a camada de transporte estar pronta (cifrada ou direta):

```mermaid
sequenceDiagram
    participant Host as Host
    participant Viewer as Viewer

    Host->>Viewer: Message{ Hash{ salt, challenge } }
    Note over Viewer: h1 = SHA256(password || salt)
    Note over Viewer: h2 = SHA256(h1 || challenge)
    Viewer->>Host: Message{ LoginRequest{ username, password: h2, my_id, my_name, version } }
    Note over Host: Recalcula h2 e compara em tempo constante (subtle.ConstantTimeCompare)
    alt Senha válida
        Host->>Viewer: Message{ LoginResponse{ peer_info: PeerInfo{...} } }
    else Senha inválida
        Host->>Viewer: Message{ LoginResponse{ error: "Wrong Password" } }
    end
```

---

## 5. Mensagens de Sessão (`Message` — `message.proto`)

O envelope principal é `hbb.Message` (tags exatas de `libs/base/protos/message.proto`):

| Tag | Campo | Direção | Descrição |
|---|---|---|---|
| `3` | `SignedId` | Host -> Viewer | Identidade + chave pública Curve25519 assinada com Ed25519 |
| `4` | `PublicKey` | Viewer -> Host | Chave pública efêmera + chave simétrica selada com NaCl Box |
| `5` | `TestDelay` | Bidirecional | Ping/RTT de latência e controle de bitrate |
| `6` | `VideoFrame` | Host -> Viewer | Quadros de tela (`vp9s=6`, `rgb=7`, `yuv=8`, `h264s=10`, `h265s=11`, `vp8s=12`, `av1s=13`, `display=14`, extensão GoDesk `jpegs=15`) |
| `7` | `LoginRequest` | Viewer -> Host | Credenciais com hash duplo SHA-256, opções de sessão e tipo de sessão |
| `8` | `LoginResponse` | Host -> Viewer | `PeerInfo` (displays, hostname, plataforma, versão) ou `error` |
| `9` | `Hash` | Host -> Viewer | `salt` + `challenge` aleatório para autenticação |
| `10` | `MouseEvent` | Viewer -> Host | `mask` (3 bits inferiores = tipo, bits `>> 3` = botões), `x`, `y` (zigzag `sint32`) |
| `15` | `KeyEvent` | Viewer -> Host | `down`, `press`, `control_key`, `chr`, `unicode`, `seq`, `modifiers`, `mode` |
| `16` | `Clipboard` | Bidirecional | Sincronização de área de transferência |
| `17` | `FileAction` | Viewer -> Host | `read_dir`, `send`, `receive`, `create`, `remove_dir`, `remove_file`, `rename`, `cancel` |
| `18` | `FileResponse` | Host -> Viewer | `dir`, `block` (chunks de 128 KiB), `error`, `done`, `digest` |
| `19` | `Misc` | Bidirecional | `chat_message=4`, `switch_display=5`, `option=7`, `close_reason=9`, `refresh_video=10`, `video_received=12` |

### 5.1. Codificação de `MouseEvent.mask` (`src/common.rs`)

- **Tipo de evento** (`mask & 0x07`):
  - `0` = `MOUSE_TYPE_MOVE`
  - `1` = `MOUSE_TYPE_DOWN`
  - `2` = `MOUSE_TYPE_UP`
  - `3` = `MOUSE_TYPE_WHEEL` (`x` = delta horizontal, `y` = delta vertical)
  - `4` = `MOUSE_TYPE_TRACKPAD`
  - `5` = `MOUSE_TYPE_MOVE_RELATIVE`
- **Botão** (`mask >> 3`):
  - `0x01` = Esquerdo (`MOUSE_BUTTON_LEFT`)
  - `0x02` = Direito (`MOUSE_BUTTON_RIGHT`)
  - `0x04` = Meio / Roda (`MOUSE_BUTTON_WHEEL`)
  - `0x08` = Voltar (`MOUSE_BUTTON_BACK`)
  - `0x10` = Avançar (`MOUSE_BUTTON_FORWARD`)

---

## 6. Protocolo Rendezvous & Relay (`RendezvousMessage`)

Compatível com `hbbs` e `hbbr` (`hbb_common/protos/rendezvous.proto`):

- **Tags do `RendezvousMessage.union`**:
  - `6`: `RegisterPeer` (`id`, `serial`)
  - `7`: `RegisterPeerResponse` (`request_pk`)
  - `8`: `PunchHoleRequest` (`id`, `nat_type`, `licence_key`, `conn_type`, `token`, `version`, `udp_port`, `force_relay`)
  - `9`: `PunchHole` (`socket_addr`, `relay_server`, `nat_type`, `udp_port`, `force_relay`)
  - `10`: `PunchHoleSent` (`socket_addr`, `id`, `relay_server`, `nat_type`, `version`)
  - `11`: `PunchHoleResponse` (`socket_addr`, `pk`, `failure`, `relay_server`, `nat_type`, `is_local`, `other_failure`)
  - `15`: `RegisterPk` (`id`, `uuid`, `pk`, `old_id`, `no_register_device`)
  - `16`: `RegisterPkResponse` (`result`, `keep_alive`)
  - `18`: `RequestRelay` (`id`, `uuid`, `socket_addr`, `relay_server`, `secure`, `licence_key`, `conn_type`, `token`)
  - `19`: `RelayResponse` (`socket_addr`, `version`, `relay_server`, `id`, `pk`, `refuse_reason`)
  - `20`: `TestNatRequest` / `21`: `TestNatResponse`
- **`AddrMangle`**: Endereços IPv4+porta trafegados no `hbbs` usam ofuscação simples compatível com `hbb_common::AddrMangle` (encoding compacto com timestamp).

---

## 7. Decisões de Arquitetura do GoDesk

1. **Zero CGO no Binário Principal:**
   - Captura de tela no Windows via syscalls diretas `user32.dll` + `gdi32.dll` (`BitBlt` / `GetDIBits`) com interface `capture.Capturer` pronta para backend DXGI Desktop Duplication e backends Linux (X11/PipeWire) e macOS (CoreGraphics).
   - Injeção de mouse/teclado no Windows via `user32.dll` (`SendInput`, `SetCursorPos`, `GetSystemMetrics`).
2. **Mínimo de Dependências Externas:**
   - Codec Protobuf v3 implementado diretamente em Go puro (`internal/protocol/wire.go`) — sem necessidade de `protoc` para compilar.
   - Servidor WebSocket RFC 6455 em Go puro (`internal/web/ws.go`).
   - Apenas 1 dependência externa oficial: `golang.org/x/crypto` (para `nacl/box` e `nacl/secretbox`, garantindo compatibilidade criptográfica real com `libsodium`/`sodiumoxide`).
3. **Binário Único com UI Web Embutida (`//go:embed`):**
   - `godesk` inicia simultaneamente (ou por modo configurável via flags):
     - **Host Server** (escuta conexões diretas na porta `21118` e opcionalmente registra-se em um servidor `hbbs`/`hbbr`);
     - **Web UI + Viewer Proxy** (servidor HTTP/WebSocket local em `http://127.0.0.1:8080` com interface moderna de controle remoto em HTML5 Canvas, chat em tempo real e gerenciador de arquivos).
4. **Estrutura de Diretórios (`godesk/`):**

```text
godesk/
├── cmd/godesk/              # Ponto de entrada CLI (host, viewer, web UI, genkey)
├── docs/ARCHITECTURE.md     # Este documento de engenharia reversa
├── protos/                  # Schemas .proto de referência (message.proto, rendezvous.proto)
└── internal/
    ├── protocol/            # Encoder/decoder Protobuf v3 wire + tipos Message e RendezvousMessage
    ├── transport/           # Framing BytesCodec (1-4 bytes LE) + FramedConn criptografado
    ├── crypto/              # Ed25519 SignedId, NaCl Box/SecretBox, SHA-256 auth challenge
    ├── rendezvous/          # Cliente hbbs/hbbr (RegisterPeer, RegisterPk, PunchHole, Relay) + AddrMangle
    ├── capture/             # Captura de tela Windows (GDI/Win32) + abstração multiplataforma + JPEG/RGB
    ├── input/               # Injeção de mouse e teclado Windows (SendInput) + abstração multiplataforma
    ├── fs/                  # Transferência de arquivos compatível com FileAction/FileResponse
    ├── host/                # Servidor de sessões remotas (direct + rendezvous/relay)
    ├── viewer/              # Cliente de sessão remota (direct + relay)
    └── web/                 # Servidor HTTP + WebSocket RFC 6455 + UI Web embutida (HTML/CSS/JS)
```
