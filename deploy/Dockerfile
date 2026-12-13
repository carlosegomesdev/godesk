# GoDesk signaling + relay server.
#   docker build -f deploy/Dockerfile -t godesk-server .
#   docker run -d --name godesk-server --restart unless-stopped \
#     -p 21116:21116/tcp -p 21116:21116/udp -p 21117:21117/tcp \
#     -v godesk-data:/data godesk-server
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /godesk-server ./cmd/godesk-server \
 && mkdir -p /data /uso

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /godesk-server /godesk-server
# Owned by the image's nonroot user so a fresh named volume is writable.
COPY --from=build --chown=65532:65532 /data /data
# 13/12/2026 Carlos Batista - /uso: consumo do relay (-uso-relay) num volume separado da chave, para
# o painel do Amet ler sem enxergar id_ed25519.
COPY --from=build --chown=65532:65532 /uso /uso
VOLUME ["/data"]
EXPOSE 21116/tcp 21116/udp 21117/tcp
ENTRYPOINT ["/godesk-server", "-data", "/data"]
