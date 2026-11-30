#!/usr/bin/env bash
# Publishes the current code to the Ziv server on Google Cloud (ADR 022).
# Builds here (the server has only 1 GB of RAM), copies with rsync and
# restarts the service. Migrations run by themselves when the server starts.
#
#   bash scripts/deploy-gcp.sh
#
# Needs the SSH key ~/.ssh/ziv-gcp (its public half is in the VM's metadata).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# By name: the VM's IP can change on a stop/start; DuckDNS follows it.
HOST="${ZIV_HOST:-ziv@zivapp.duckdns.org}"
URL="${ZIV_URL:-https://zivapp.duckdns.org}"
KEY="${ZIV_SSH_KEY:-$HOME/.ssh/ziv-gcp}"
# Some networks drop SSH packets marked for priority (DSCP); IPQoS=none avoids it.
SSHO="-o IPQoS=none -o ServerAliveInterval=5"
OUT="$(mktemp -d)"
trap 'rm -rf "$OUT"' EXIT

mkdir -p "$OUT/frontend" "$OUT/agent" "$OUT/porteiro"
echo "1/6 site"
(cd "$ROOT/frontend" && mise x -- npm run build >/dev/null)
cp -r "$ROOT/frontend/dist" "$OUT/frontend/"
echo "2/6 servidor"
(cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 mise x -- go build -trimpath -o "$OUT/server" ./cmd/server)
# The vault key change (docs/INFRASTRUCTURE.md) runs on the server when asked.
(cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 mise x -- go build -trimpath -o "$OUT/trocarchave" ./cmd/trocarchave)
echo "3/6 porteiro"
# The box every app's internet goes through (ADR 051). Static binary built
# here; the server only wraps it in an image. The tag is the binary's hash,
# so the Ziv swaps the porteiro only when the program changed.
(cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 mise x -- go build -trimpath -ldflags="-s -w" -o "$OUT/porteiro/porteiro" ./cmd/porteiro)
cp "$ROOT/deploy/porteiro/Containerfile" "$OUT/porteiro/Containerfile"
PORTEIRO_IMAGE="localhost/ziv/porteiro:$(sha256sum "$OUT/porteiro/porteiro" | cut -c1-12)"
echo "4/6 agente (aponta para $URL, assinado)"
# The release key never goes to the server (ADR 048): the Agente is signed
# here, and the PCs install only updates with this signature.
SIGNING_KEY="${ZIV_AGENT_SIGNING_KEY:-$HOME/.ziv-producao/agente-assinatura.key}"
if [[ ! -f "$SIGNING_KEY" ]]; then
	echo "Falta a chave de assinatura do Agente em $SIGNING_KEY (ver docs/seguranca-fase0-passo-a-passo.md)." >&2
	exit 1
fi
UPDATE_KEY="$(cd "$ROOT/backend" && mise x -- go run ./cmd/agentkey publica "$SIGNING_KEY")"
(cd "$ROOT/backend" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 mise x -- go build -trimpath \
  -ldflags "-H=windowsgui -X main.hubURL=$URL -X main.updateKey=$UPDATE_KEY" -o "$OUT/agent/AppHubAgente.exe" ./cmd/agent)
(cd "$ROOT/backend" && mise x -- go run ./cmd/agentkey assinar "$SIGNING_KEY" "$OUT/agent/AppHubAgente.exe")
echo "5/6 enviando e reiniciando"
cp "$ROOT/deploy/backup-banco.sh" "$OUT/backup-banco.sh"
# Files that live only on the server are never deleted by the copy.
rsync -a --delete --exclude ziv.env --exclude .dbpw \
  --exclude backup.env --exclude backup-recipient.txt --exclude backup-gcp.json --partial -e "ssh -i $KEY $SSHO" "$OUT/" "$HOST:ziv/"
# The porteiro image is built before the restart; ziv.env names it.
ssh -i "$KEY" $SSHO "$HOST" "podman image exists $PORTEIRO_IMAGE || podman build -q -t $PORTEIRO_IMAGE ~/ziv/porteiro >/dev/null"
ssh -i "$KEY" $SSHO "$HOST" "sed -i '/^PORTEIRO_IMAGE=/d' ~/ziv/ziv.env && echo PORTEIRO_IMAGE=$PORTEIRO_IMAGE >> ~/ziv/ziv.env"
ssh -i "$KEY" $SSHO "$HOST" 'systemctl --user restart ziv && sleep 4 && systemctl --user is-active ziv'
curl -fsS -o /dev/null -w "site: %{http_code}\n" "$URL/"
echo "6/6 caddy"
if ssh -i "$KEY" $SSHO "$HOST" 'sudo cat /etc/caddy/Caddyfile' | cmp -s - "$ROOT/deploy/Caddyfile"; then
	echo "caddy: sem mudança"
else
	scp -q -i "$KEY" $SSHO "$ROOT/deploy/Caddyfile" "$HOST:/tmp/Caddyfile.ziv"
	ssh -i "$KEY" $SSHO "$HOST" 'sudo caddy validate --adapter caddyfile --config /tmp/Caddyfile.ziv && sudo install -m 644 /tmp/Caddyfile.ziv /etc/caddy/Caddyfile && sudo systemctl reload caddy && rm /tmp/Caddyfile.ziv && echo "caddy: recarregado"'
fi
