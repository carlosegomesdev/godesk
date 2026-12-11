<p align="center">
  <img src="assets/logo.png" alt="GoDesk Logo" width="112" />
</p>

<h1 align="center">GoDesk</h1>

**GoDesk** é a reescrita em **Go** do protocolo e núcleo de acesso remoto, construída a partir da engenharia reversa completa do código-fonte deste repositório (veja [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)).

## Recursos Implementados

- **Protocolo Wire Compatível com RustDesk**:
  - Framing binário variável de 1–4 bytes LE (`BytesCodec`) com proteção contra CVE-2026-73108.
  - Serialização Protobuf v3 nativa em Go puro para `hbb.Message` e `hbb.RendezvousMessage` (sem necessidade de `protoc`).
  - Criptografia ponta a ponta: assinatura **Ed25519** (`SignedId`), troca de chave efêmera **Curve25519 / NaCl Box** (`PublicKey`), cifragem de fluxo **XSalsa20-Poly1305** (`NaCl SecretBox`) com nonces monotônicos `LE64` (`kx_version` 0 e 1).
  - Autenticação challenge-response **SHA-256 duplo com salt** (`Hash` -> `LoginRequest` -> `LoginResponse`).
  - Conexão direta TCP (`:21118`) e cliente **Rendezvous/Relay** compatível com `hbbs` (`:21116`) e `hbbr` (`:21117`).
- **Host Windows Zero-CGO**:
  - Captura de tela multi-monitor via Win32 GDI (`user32.dll` / `gdi32.dll`) com detecção de frames estáticos e encoding JPEG de baixa latência.
  - Controle remoto completo de mouse e teclado via Win32 `SendInput`.
  - Abstrações multiplataforma prontas para Linux/macOS (`capture_other.go`, `input_other.go`).
- **Chat e Transferência de Arquivos**:
  - Chat bidirecional em tempo real (`Misc::ChatMessage`).
  - Navegação de diretórios/drives, criação de pastas, exclusão, renomeação, download e upload em blocos de 128 KiB (`FileAction` / `FileResponse`).
- **Binário Único com Interface Web Embutida (`//go:embed`)**:
  - Interface escura em HTML5 Canvas + WebSocket RFC 6455 em Go puro (`http://127.0.0.1:8080`).

## Setup (Instalador Windows) & Deploy Automático

### 1. Compilar o Instalador Localmente
```powershell
cd godesk
.\scripts\build-release.ps1
```
Isso gera em `dist/`:
- `dist\GoDesk.exe` — executável portátil (Windows GUI, sem console)
- `dist\GoDesk-Setup.exe` — instalador Windows nativo (instala em `%LOCALAPPDATA%\GoDesk`, cria atalhos na Área de Trabalho e Menu Iniciar, registra Desinstalar no Painel de Controle e preserva seu `godesk.json`)
- `dist\SHA256SUMS.txt` — hashes SHA-256 para validação do auto-updater

### 2. Publicar Nova Versão (Deploy Automático)
Sempre que o arquivo `VERSION` for alterado na branch `main`, o workflow `.github/workflows/release.yml` executa os testes, compila `GoDesk.exe` + `GoDesk-Setup.exe` e publica automaticamente a **GitHub Release**.

Atalho em 1 comando:
```powershell
.\scripts\release.ps1 0.2.1
```

### 3. Atualização Automática no App
O **GoDesk** verifica automaticamente novas releases no GitHub ao abrir (e a cada 30 min, ou em **Configurações → Sobre → Verificar Atualizações**). Quando houver versão nova, exibe o botão **✨ Atualizar** no topo — ao clicar, baixa o novo `GoDesk.exe`, valida o SHA-256, substitui o binário e reinicia automaticamente.

## Como Compilar e Executar

> **Pré-requisito:** Go 1.22+ instalado (`https://go.dev/dl/` ou `winget install GoLang.Go`).

```powershell
cd godesk
go mod tidy
go test ./...
# Compila como aplicativo Windows nativo (sem janela preta de console ao abrir pelo .exe)
go build -ldflags="-H=windowsgui" -o godesk.exe ./cmd/godesk
```

### Executar (Aplicativo `.exe` direto)

Basta dar **duplo clique** em `godesk.exe` (ou rodar `.\godesk.exe` no PowerShell). O GoDesk inicia o host em segundo plano e abre automaticamente a janela do aplicativo em modo Desktop App (`msedge`/`chrome --app`).

Você pode configurar sua **Senha Fixa (Permanente)** diretamente dentro do aplicativo na seção **Senha Fixa (Acesso Permanente)** (com escolha entre *Usar fixa e temporária*, *Somente senha fixa* ou *Somente senha temporária*), ou pela linha de comando:

### Exemplos de Flags

```powershell
# Definir uma senha fixa direto pela linha de comando e exigir somente a senha fixa
.\godesk.exe --fixed-password "MinhaSenhaFixa123" --password-mode permanent

# Apenas Host headless (sem abrir janela), compatível com cliente RustDesk em acesso direto por IP
.\godesk.exe --mode host --no-window --secure-direct=false --fixed-password "MinhaSenha"

# Host registrado em um servidor RustDesk hbbs/hbbr próprio
.\godesk.exe --rendezvous rs.meudominio.com:21116 --relay rs.meudominio.com:21117 --key "<CHAVE_PUB_BASE64>"
```
