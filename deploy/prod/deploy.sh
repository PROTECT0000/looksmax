#!/usr/bin/env bash
# Build the arm64 image locally, ship it to the server, migrate, seed catalogs and restart.
# Usage: deploy/prod/deploy.sh <host-ip> [--demo]   (needs SSH access as ubuntu@host)
# --demo re-seeds the three demo accounts, then gives them face photos and an analysis (demo-faces.sh).
set -euo pipefail
HOST="${1:?host ip}"; DEMO="${2:-}"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
docker build --platform linux/arm64 -t looksmax:latest .
rsync -az --delete --exclude '.env' deploy/ "ubuntu@$HOST:/opt/looksmax/deploy/"
docker save looksmax:latest | gzip -1 | ssh "ubuntu@$HOST" 'docker load'
ssh "ubuntu@$HOST" "cd /opt/looksmax/deploy/prod && \
  docker compose up -d postgres rustfs && \
  docker compose run --rm --no-deps api migrate && \
  docker compose run --rm --no-deps --entrypoint /usr/local/bin/looksmax-seed api -dir /seed -skip-embed && \
  if [ '$DEMO' = '--demo' ]; then docker compose run --rm --no-deps --entrypoint /usr/local/bin/looksmax-seed api -dir /seed -skip-embed -demo; fi && \
  docker compose up -d && docker image prune -f >/dev/null"
if [ "$DEMO" = '--demo' ]; then
	APP_DOMAIN="$(grep -E '^APP_DOMAIN=' deploy/prod/.env | cut -d= -f2-)"
	until curl -fsS "https://$APP_DOMAIN/healthz" >/dev/null 2>&1; do sleep 3; done
	deploy/prod/demo-faces.sh "$HOST"
fi
