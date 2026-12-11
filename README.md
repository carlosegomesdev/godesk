<p align="center">
  <img src="assets/logo.png" alt="GoDesk Logo" width="112" />
</p>

<h1 align="center">GoDesk</h1>

**GoDesk** é um aplicativo de acesso remoto rápido, seguro e portátil escrito em **Go** puro, com criptografia ponta a ponta, conexão direta por ID e senha, transferência de arquivos, chat em tempo real e atualização automática.

## Recursos Implementados

- **Protocolo Binário Criptografado de Alta Performance**:
  - Framing binário variável de 1–4 bytes LE (`BytesCodec`) com proteção contra pacotes inválidos/oversized.
  - Serialização Protobuf v3 nativa em Go puro para sinalização e sessão (sem necessidade de `protoc`).
  - Criptografia ponta a ponta: assinatura **Ed25519**, troca de chave efêmera **Curve25519 / NaCl Box**, cifragem de fluxo **XSalsa20-Poly1305** (`NaCl SecretBox`) com nonces monotônicos.
  - Autenticação challenge-response **SHA-256 duplo com salt** (suporte a senha temporária e senha fixa permanente).
  - Conexão automática por **ID e Senha** (rede pública integrada, descoberta automática na LAN via UDP `21119` e conexão direta TCP `21118`).
- **Host Windows Zero-CGO**:
  - Captura de tela multi-monitor via Win32 GDI (`user32.dll` / `gdi32.dll`) com DPI Awareness Per-Monitor V2 e detecção de frames estáticos.
  - Controle remoto completo de mouse e teclado via Win32 `SendInput`.
  - Sincronização bidirecional de área de transferência (Clipboard) nativa no Windows.
  - Abstrações multiplataforma prontas para Linux/macOS.
- **Viewer com Decodificação GPU**:
  - Suporte a **JPEG** e decodificação acelerada por hardware via **WebCodecs (`VP8`, `VP9`, `H.264`, `AV1`)**.
  - Chat bidirecional em tempo real e gerenciador de arquivos completo (navegação, upload, download em blocos de 128 KiB, criar pasta e excluir).
  - Interface Desktop moderna com temas **Escuro e Claro**, sessões recentes, favoritos e barra flutuante recolhível.

## Setup (Instalador Windows) & Deploy Automático

### 1. Compilar para Todas as Plataformas Localmente
```powershell
.\scripts\build-release.ps1
```
Isso gera em `dist/`:
- `dist\GoDesk-Setup-x64.exe` — Instalador Windows 64-bit (com atalhos e registro em Adicionar/Remover Programas)
- `dist\GoDesk-Setup-x86.exe` — Instalador Windows 32-bit (x86)
- `dist\GoDesk-windows-x64.exe` / `dist\GoDesk-windows-x86.exe` — Executáveis portáteis Windows (64-bit e 32-bit)
- `dist\godesk-macos-amd64` / `dist\godesk-macos-arm64` — Binários macOS (Intel e Apple Silicon)
- `dist\godesk-linux-amd64` / `dist\godesk-linux-arm64` — Binários Linux (x64 e ARM64)
- `dist\SHA256SUMS.txt` — Hashes SHA-256 para validação do auto-updater

### 2. Publicar Nova Versão (Deploy Automático)
Sempre que o arquivo `VERSION` for alterado na branch `main`, o workflow `.github/workflows/release.yml` executa os testes, compila `GoDesk.exe` + `GoDesk-Setup.exe` e publica automaticamente a **GitHub Release**.

Atalho em 1 comando:
```powershell
.\scripts\release.ps1 0.2.4
```

### 3. Atualização Automática no App
O **GoDesk** verifica automaticamente novas releases no GitHub ao abrir (e a cada 30 min, ou em **Configurações → Sobre → Verificar Atualizações**). Quando houver versão nova, exibe o botão **✨ Atualizar** no topo — ao clicar, baixa o novo `GoDesk.exe`, valida o SHA-256, substitui o binário e reinicia automaticamente.

## Como Compilar e Executar

> **Pré-requisito:** Go 1.22+ instalado (`https://go.dev/dl/` ou `winget install GoLang.Go`).

```powershell
go mod tidy
go test ./...
go build -trimpath -ldflags="-s -w -H=windowsgui" -o GoDesk.exe ./cmd/godesk
```

### Exemplos de Flags

```powershell
# Definir uma senha fixa direto pela linha de comando e exigir somente a senha fixa
.\GoDesk.exe --fixed-password "MinhaSenhaFixa123" --password-mode permanent

# Apenas Host headless (sem abrir janela)
.\GoDesk.exe --mode host --no-window --fixed-password "MinhaSenha"

# Host usando um servidor de sinalização/relay próprio (opcional)
.\GoDesk.exe --rendezvous rs.meudominio.com:21116 --relay rs.meudominio.com:21117 --key "<CHAVE_PUB_BASE64>"
```
