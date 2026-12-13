<p align="center">
  <img src="assets/logo.png" alt="GoDesk Logo" width="112" />
</p>

<h1 align="center">GoDesk</h1>

<p align="center">
  <strong>Acesso remoto multiplataforma de alta performance escrito em Go puro.</strong><br />
  Desenvolvido por <strong>Carlos Batista</strong>
</p>

---

## Visão Geral

**GoDesk** é uma solução de acesso remoto leve, portátil e segura desenvolvida integralmente em **Go** (zero dependências CGO), projetada para operar com baixa latência em **Windows (64-bit e 32-bit)**, **macOS (Intel e Apple Silicon)** e **Linux (x64 e ARM64)**.

A arquitetura combina protocolo binário próprio sobre Protobuf v3, criptografia ponta a ponta baseada em **Ed25519 + Curve25519/NaCl**, conexão simplificada por **ID e Senha** sem configuração prévia de servidor, transferência de arquivos, sincronização de área de transferência e atualização automática validada por SHA-256.

---

## Principais Recursos

- **Conexão Zero-Config (ID & Senha)**
  - Identificação automática por Peer ID de 9 dígitos, descoberta em rede local via UDP (`21119`), conexão direta TCP (`21118`) e roteamento via servidor de sinalização/relay.
  - Suporte a **senha temporária**, **senha fixa permanente** (acesso não supervisionado) e modos combinados.
- **Segurança Ponta a Ponta**
  - Identidade criptográfica **Ed25519**, troca efêmera de chaves **Curve25519 (`NaCl Box`)** e cifragem autenticada **XSalsa20-Poly1305 (`NaCl SecretBox`)** com nonces monotônicos.
  - Autenticação challenge-response **SHA-256 duplo com salt** e comparação em tempo constante.
  - Permissões granulares no host (teclado/mouse, área de transferência, transferência de arquivos e modo direto seguro).
- **Multiplataforma Nativo (Zero-CGO)**
  - **Windows (`x64` e `x86`)**: captura multi-monitor Win32 GDI com Per-Monitor DPI Awareness V2, reuso de buffer RGBA e failover automático multi-estratégia para GPUs antigas/básicas (`CreateDIBSection` → `GetDIBits` → `SRCCOPY` → `GetWindowDC` → DC por monitor), injeção via `SendInput` (ABI nativa 64-bit e 32-bit) e clipboard Win32.
  - **macOS (`amd64` e `arm64`)**: captura nativa via `screencapture`, clipboard via `pbpaste`/`pbcopy` e controle de entrada via `cliclick`/`osascript`.
  - **Linux (`amd64` e `arm64`)**: captura Wayland/X11 (`grim`, `scrot`, `import`, `ffmpeg` + `xrandr`), clipboard (`wl-copy`/`xclip`/`xsel`) e controle via `xdotool`.
- **Viewer Acelerado & Compatibilidade com GPUs Antigas**
  - Decodificação via **WebCodecs (`VP8`, `VP9`, `H.264`, `AV1`)** com detecção real de capacidades, fallback automático para **decodificação em software (`prefer-software`)**, modo compatibilidade de vídeo (`--software-gpu` ou Configurações → Geral) e renderização JPEG com fallback `Image()`.
  - Interface desktop nativa embutida (`//go:embed`) com temas **Escuro e Claro**, sessões recentes, favoritos, chat bidirecional, gerenciador de arquivos (blocos de 128 KiB) e barra flutuante recolhível.
- **Instalador Windows & Atualização Automática**
  - Instalador nativo (`GoDesk-Setup-x64.exe` / `GoDesk-Setup-x86.exe`) com atalhos e registro em Programas e Recursos.
  - Auto-updater integrado com verificação **SHA-256** e substituição atômica do binário.

---

## Downloads & Releases

Os binários pré-compilados para todas as plataformas estão disponíveis em [GitHub Releases](https://github.com/carlosegomesdev/godesk/releases/latest):

| Plataforma | Arquitetura | Arquivo |
|---|---|---|
| **Windows** (Instalador) | 64-bit (`x64`) / 32-bit (`x86`) | `GoDesk-Setup-x64.exe` / `GoDesk-Setup-x86.exe` |
| **Windows** (Portátil) | 64-bit (`x64`) / 32-bit (`x86`) | `GoDesk-windows-x64.exe` / `GoDesk-windows-x86.exe` |
| **macOS** | Intel (`amd64`) / Apple Silicon (`arm64`) | `godesk-macos-amd64` / `godesk-macos-arm64` |
| **Linux** | `x64` (`amd64`) / `ARM64` | `godesk-linux-amd64` / `godesk-linux-arm64` |

Todos os artefatos acompanham `SHA256SUMS.txt` para verificação de integridade.

---

## Compilação Local

> **Requisito:** Go 1.22+ (`https://go.dev/dl/`)

```powershell
# Executar suite de testes
go test -v ./...

# Compilar todos os alvos (Windows x64/x86 + Setup, macOS e Linux) em dist/
.\scripts\build-release.ps1
```

### Compilação rápida (Windows / macOS / Linux)

```bash
# Linux / macOS
go build -trimpath -ldflags="-s -w" -o godesk ./cmd/godesk

# Windows (GUI sem console)
go build -trimpath -ldflags="-s -w -H=windowsgui" -o GoDesk.exe ./cmd/godesk
```

### Flags de Linha de Comando

```powershell
# Configurar senha fixa permanente via CLI
.\GoDesk.exe --fixed-password "MinhaSenhaForte" --password-mode permanent

# Executar apenas como Host headless (sem abrir interface)
.\GoDesk.exe --mode host --no-window --fixed-password "MinhaSenhaForte"

# Executar em modo compatibilidade de vídeo (GPUs antigas/básicas)
.\GoDesk.exe --software-gpu

# Utilizar servidor próprio de sinalização e relay (opcional)
.\GoDesk.exe --rendezvous id.seudominio.com:21116 --relay relay.seudominio.com:21117 --key "<CHAVE_PUB_BASE64>"
```

---

## Conexão entre redes diferentes (servidor gratuito)

Fora da rede local, host e viewer se encontram pelo **`godesk-server`** (`cmd/godesk-server`), um servidor de sinalização + relay em Go puro incluído neste repositório. Ele roda de graça em uma VM **Oracle Cloud Always Free** e não exige abrir portas nos roteadores dos usuários; o tráfego continua cifrado de ponta a ponta.

Passo a passo de instalação, Docker e configuração dos clientes: [`docs/SERVER.md`](docs/SERVER.md).

---

## Release & CI/CD

O pipeline [`.github/workflows/release.yml`](.github/workflows/release.yml) monitora alterações no arquivo [`VERSION`](VERSION) na branch `main`, executa os testes automatizados (incluindo validação de ABI `x64` e `x86`), compila todos os artefatos multiplataforma e publica automaticamente a nova **GitHub Release**.

```powershell
# Bump de versão, commit e publicação automática
.\scripts\release.ps1 0.3.1
```

---

## Arquitetura

Para detalhes sobre o protocolo binário, camadas de transporte, criptografia e layout de pacotes, consulte [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

---

## Autor

**Desenvolvido por Carlos Batista**
