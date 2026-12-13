# Servidor GoDesk (sinalização + relay)

Na mesma rede, o GoDesk conecta direto (descoberta LAN na porta UDP 21119 e TCP 21118). Para conectar **entre redes diferentes** (casa ↔ escritório, 4G, CGNAT), os dois lados precisam de um ponto de encontro na internet: o `godesk-server`.

- **Sinalização** (UDP + TCP `21116`): o host registra o seu ID e mantém um heartbeat UDP; o viewer pede a conexão pelo ID.
- **Relay** (TCP `21117`): o host e o viewer abrem uma conexão de saída para o relay, que junta as duas pelo UUID da sessão e repassa os bytes.

Como as duas conexões são **de saída**, nenhum dos lados precisa abrir porta no roteador. O tráfego continua cifrado de ponta a ponta (NaCl) entre host e viewer: o servidor não vê a tela, o teclado nem a senha.

O servidor é um binário Go único, sem dependências, e usa pouca CPU e memória. O consumo principal é banda: uma sessão usa em média de 0,5 a 3 Mbit/s.

---

## Hospedagem gratuita: Oracle Cloud Always Free

A camada Always Free da Oracle oferece VMs permanentes (não é período de teste), com IP público, UDP liberado e **10 TB/mês de tráfego de saída**, mais que suficiente para um projeto aberto.

1. Crie uma conta em <https://www.oracle.com/cloud/free/>. Ela pede cartão para validar a identidade, mas recursos marcados como *Always Free* não são cobrados.
2. **Compute → Instances → Create instance**
   - Imagem: Ubuntu 24.04
   - Shape: `VM.Standard.A1.Flex` (ARM, 1 OCPU e 6 GB bastam) ou `VM.Standard.E2.1.Micro` (x86)
   - Anote o **IP público** e baixe a chave SSH.
3. **Liberar as portas na nuvem**: *Networking → Virtual Cloud Networks → (sua VCN) → Security Lists → Default → Add Ingress Rules*, com origem `0.0.0.0/0`:
   - TCP `21116`
   - UDP `21116`
   - TCP `21117`
4. **Instalar o servidor** (via SSH na VM). Use `arm64` para a shape A1 e `amd64` para a E2:

   ```bash
   ARCH=arm64   # ou amd64
   sudo curl -L -o /usr/local/bin/godesk-server \
     https://github.com/carlosegomesdev/godesk/releases/latest/download/godesk-server-linux-$ARCH
   sudo chmod +x /usr/local/bin/godesk-server

   sudo useradd --system --home /var/lib/godesk --shell /usr/sbin/nologin godesk
   sudo mkdir -p /var/lib/godesk && sudo chown godesk:godesk /var/lib/godesk

   sudo curl -L -o /etc/systemd/system/godesk-server.service \
     https://raw.githubusercontent.com/carlosegomesdev/godesk/main/deploy/godesk-server.service
   sudo systemctl daemon-reload
   sudo systemctl enable --now godesk-server
   ```

5. **Liberar as portas no firewall do Ubuntu.** As imagens da Oracle vêm com regras `iptables` que bloqueiam tudo menos SSH:

   ```bash
   sudo iptables -I INPUT -p tcp --dport 21116 -j ACCEPT
   sudo iptables -I INPUT -p udp --dport 21116 -j ACCEPT
   sudo iptables -I INPUT -p tcp --dport 21117 -j ACCEPT
   sudo apt-get install -y iptables-persistent && sudo netfilter-persistent save
   ```

6. **Pegar a chave pública do servidor:**

   ```bash
   sudo -u godesk godesk-server -data /var/lib/godesk -print-key
   journalctl -u godesk-server -f     # logs em tempo real
   ```

   A chave privada fica em `/var/lib/godesk/id_ed25519`. **Faça backup dela**: se ela mudar, os clientes que já têm a chave antiga deixam de validar o servidor.

> Outras opções gratuitas que também servem, porque aceitam UDP e TCP com IP público: Google Cloud `e2-micro` (Always Free, 1 GB de saída/mês, pouco para relay) ou qualquer VPS/Raspberry Pi com as portas encaminhadas. Plataformas só HTTP (Render, Vercel, Railway, Cloudflare Workers) **não** servem, porque o protocolo usa UDP e TCP puro.

---

## Docker (opcional)

```bash
docker build -f deploy/Dockerfile -t godesk-server .
docker run -d --name godesk-server --restart unless-stopped \
  -p 21116:21116/tcp -p 21116:21116/udp -p 21117:21117/tcp \
  -v godesk-data:/data godesk-server
docker logs godesk-server        # mostra a chave pública na inicialização
```

---

## Usar o servidor nos clientes

### Como servidor padrão do projeto (recomendado)

Assim todo mundo que baixar o GoDesk dos Releases já sai conectando entre redes, sem configurar nada:

1. No GitHub: **Settings → Secrets and variables → Actions → Variables → New repository variable**
   - `GODESK_RENDEZVOUS_SERVER` = IP público ou domínio da VM (ex.: `203.0.113.10`)
   - `GODESK_SERVER_KEY` = a chave pública do passo 6
2. Publique uma nova versão (`.\scripts\release.ps1 x.y.z`). O workflow grava esses valores no binário.

Para builds locais, defina as mesmas variáveis de ambiente antes de rodar `.\scripts\build-release.ps1`.

### Servidor próprio em um cliente específico

```powershell
.\GoDesk.exe --rendezvous 203.0.113.10 --key "<CHAVE_PUBLICA_BASE64>"
```

Os valores ficam salvos em `godesk.json` (`rendezvous_server`, `server_public_key`). **Host e viewer precisam usar o mesmo servidor.**

---

## Opções do `godesk-server`

| Flag | Padrão | Descrição |
|---|---|---|
| `-data` | `data` | Pasta da chave do servidor (`id_ed25519`) e do registro de IDs (`peers.json`) |
| `-port` | `21116` | Porta de sinalização (UDP e TCP) |
| `-relay-port` | `21117` | Porta do relay (TCP) |
| `-relay-host` | *(vazio)* | Host:porta do relay anunciado aos clientes. Vazio = mesmo host da sinalização. Use para rodar o relay em outra máquina |
| `-print-key` | | Mostra a chave pública e sai |
| `-exigir-modo-amet` | | Recusa subir sem `AMETDESK_SEGREDO` (modo Amet: só conecta com ficha do Amet) |
| `-max-sessoes` | `0` (= 512) | Sessões de relay ao mesmo tempo |
| `-relay-kbps` | `0` (sem limite) | Velocidade do relay por sessão e por sentido, em kbit/s |
| `-relay-gb-dia` | `0` (sem limite) | Teto de GB por dia (UTC) somando as sessões; ao atingir, corta e recusa até 00:00 UTC. Segura o custo de saída da nuvem |
| `-relay-gb-mes` | `0` (sem limite) | Teto de GB por mês (UTC) somando as sessões; ao atingir, corta e recusa até o dia 1. O consumo fica em `relay-uso.json` no diretório de dados, então reiniciar não zera |
| `-uso-relay` | `relay-uso.json` no diretório de dados | Onde gravar o consumo do relay. Use outra pasta para que um painel leia o consumo sem acesso à chave do servidor |

## Segurança

- Cada ID fica vinculado ao UUID e à chave pública do host que o registrou primeiro (`peers.json`). Outra máquina não consegue assumir um ID já registrado.
- O servidor assina a chave pública do host. O viewer confere essa assinatura com `--key` e, em seguida, confere a assinatura do host com essa chave, o que impede que um terceiro se passe pelo host no meio do caminho.
- O relay não decifra nada: só repassa bytes já cifrados.
