#!/usr/bin/env bash
# Give each demo account its front + side selfie and a real face analysis, dated to its onboarding day.
# Run after `looksmax-seed -demo` (a demo re-seed deletes the accounts, photos included).
# Usage: deploy/prod/demo-faces.sh <host-ip>   (reads APP_DOMAIN and DEMO_PASSWORD from deploy/prod/.env)
set -euo pipefail
HOST="${1:?host ip}"
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
FACES="$ROOT/backend/seed/demo/faces"
APP_DOMAIN="$(grep -E '^APP_DOMAIN=' "$ROOT/deploy/prod/.env" | cut -d= -f2-)"
DEMO_PASSWORD="$(grep -E '^DEMO_PASSWORD=' "$ROOT/deploy/prod/.env" | cut -d= -f2-)"
API="https://$APP_DOMAIN/api"

for who in rafi nadia dimas; do
	email="demo.$who@looksmax.app"
	token="$(jq -n --arg e "$email" --arg p "$DEMO_PASSWORD" '{email:$e,password:$p}' |
		curl -fsS "$API/auth/login" -H 'Content-Type: application/json' --data @- | jq -r .access_token)"
	upload() { curl -fsS "$API/photos" -H "Authorization: Bearer $token" --form-string "kind=$1" -F "file=@$2;type=image/jpeg" | jq -r .id; }
	front="$(upload face_front "$FACES/$who-front.jpg")"
	side="$(upload face_side "$FACES/$who-side.jpg")"
	jq -n --arg f "$front" --arg s "$side" '{kind:"face",photo_ids:[$f,$s]}' |
		curl -fsS "$API/analyses" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' --data @- >/dev/null
	echo "$who: photos uploaded, analysis queued"
	status=queued
	for _ in $(seq 1 60); do
		sleep 5
		status="$(curl -fsS "$API/analyses?kind=face" -H "Authorization: Bearer $token" | jq -r '.[0].status')"
		case "$status" in succeeded | rejected) break ;; esac # a failed run is retried by the job queue
	done
	echo "$who: analysis $status"
done

# Date the photos and analyses to each account's onboarding day so they read as the baseline.
ssh "ubuntu@$HOST" "cd /opt/looksmax/deploy/prod && docker compose exec -T postgres psql -U postgres -d looksmax -v ON_ERROR_STOP=1" <<'SQL'
WITH demo AS (
	SELECT p.user_id, p.onboarding_completed_at AS at FROM profiles p WHERE p.consents ? 'demo_seed'
), ph AS (
	UPDATE photos SET taken_at = demo.at FROM demo
	WHERE photos.user_id = demo.user_id AND photos.kind IN ('face_front', 'face_side') RETURNING photos.id
), an AS (
	UPDATE analyses SET created_at = demo.at, completed_at = demo.at + interval '2 minutes' FROM demo
	WHERE analyses.user_id = demo.user_id AND analyses.kind = 'face' RETURNING analyses.id
)
UPDATE user_documents d SET occurred_at = demo.at FROM demo, an
WHERE d.user_id = demo.user_id AND d.kind = 'analysis' AND d.source_id = an.id;
SQL
