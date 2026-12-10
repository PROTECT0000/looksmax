#!/usr/bin/env bash
# Row Level Security proof with two test accounts and one private note each.
#
#   scripts/rls-proof.sh <base-url> [ssh-host]
#
# 1. API: A creates/reads/updates its own note; B cannot list, read, update or delete A's note (404),
#    and A's note is unchanged afterwards.
# 2. Database (only when ssh-host is given): prints the RLS policies on `notes` and repeats the attack in SQL
#    as the runtime role looksmax_app with app.user_id set to B: SELECT returns 0 rows, UPDATE/DELETE affect 0.
#
# Accounts default to the demo users; override with RLS_A_EMAIL / RLS_B_EMAIL / RLS_PASSWORD.
# The password is read from deploy/prod/.env (DEMO_PASSWORD) when RLS_PASSWORD is unset; it is never printed.
set -euo pipefail
BASE="${1:?usage: scripts/rls-proof.sh <base-url> [ssh-host]}"; BASE="${BASE%/}"
HOST="${2:-}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
A_EMAIL="${RLS_A_EMAIL:-demo.rafi@looksmax.app}"
B_EMAIL="${RLS_B_EMAIL:-demo.nadia@looksmax.app}"
PASS="${RLS_PASSWORD:-$(grep -E '^DEMO_PASSWORD=' "$ROOT/deploy/prod/.env" 2>/dev/null | cut -d= -f2- || true)}"
[ -n "$PASS" ] || { echo "set RLS_PASSWORD" >&2; exit 1; }

bold() { printf '\n\033[1m%s\033[0m\n' "$*"; }
ok() { printf '  \033[32m✔\033[0m %s\n' "$*"; }
bad() { printf '  \033[31m✘ %s\033[0m\n' "$*"; FAILED=1; }
FAILED=0

login() {
	jq -n --arg e "$1" --arg p "$PASS" '{email:$e,password:$p}' |
		curl -fsS "$BASE/api/auth/login" -H 'Content-Type: application/json' --data-binary @- | jq -r .access_token
}
# call <token> <method> <path> [json] → prints "<status> <body>"
call() {
	local args=(-sS -o /tmp/rls-proof.$$ -w '%{http_code}' -X "$2" "$BASE/api$3" -H "Authorization: Bearer $1")
	[ $# -ge 4 ] && args+=(-H 'Content-Type: application/json' --data-binary "$4")
	local code; code="$(curl "${args[@]}")"
	echo "$code $(cat /tmp/rls-proof.$$)"; rm -f /tmp/rls-proof.$$
}
# first note of the account, created when missing
ensure_note() {
	local tok="$1" title="$2" body="$3" id
	id="$(call "$tok" GET /notes | cut -d' ' -f2- | jq -r --arg t "$title" '[.[] | select(.title == $t)][0].id // empty')"
	if [ -z "$id" ]; then
		id="$(call "$tok" POST /notes "$(jq -nc --arg t "$title" --arg b "$body" '{title:$t,body:$b}')" | cut -d' ' -f2- | jq -r .id)"
	fi
	echo "$id"
}

bold "Login"
TA="$(login "$A_EMAIL")"; ok "A = $A_EMAIL"
TB="$(login "$B_EMAIL")"; ok "B = $B_EMAIL"

bold "One private note per account"
NA="$(ensure_note "$TA" "Catatan rahasia A" "Instruksi barber: low taper, sisi 2 cm.")"; ok "A's note id: $NA"
NB="$(ensure_note "$TB" "Catatan rahasia B" "Coba serum niacinamide 2 minggu.")"; ok "B's note id: $NB"

bold "A can read and change its own note"
r="$(call "$TA" GET "/notes/$NA")"
[ "${r%% *}" = 200 ] && ok "A GET  /notes/{A}   → 200  body: $(echo "${r#* }" | jq -r .body)" || bad "A GET → ${r%% *}"
NEW_BODY="Instruksi barber: low taper, sisi 2 cm. (diubah $(date '+%H:%M:%S'))"
r="$(call "$TA" PATCH "/notes/$NA" "$(jq -nc --arg b "$NEW_BODY" '{body:$b}')")"
[ "${r%% *}" = 200 ] && ok "A PATCH /notes/{A}  → 200  body: $(echo "${r#* }" | jq -r .body)" || bad "A PATCH → ${r%% *}"

bold "B cannot read or change A's note"
r="$(call "$TB" GET /notes)"
if echo "${r#* }" | jq -e --arg id "$NA" 'any(.[]; .id == $id)' >/dev/null; then bad "B's list contains A's note"; else ok "B GET  /notes       → $(echo "${r#* }" | jq length) note(s), A's note not among them"; fi
for m in GET PATCH DELETE; do
	if [ "$m" = PATCH ]; then r="$(call "$TB" PATCH "/notes/$NA" '{"body":"diretas oleh B"}')"; else r="$(call "$TB" "$m" "/notes/$NA")"; fi
	[ "${r%% *}" = 404 ] && ok "B $m /notes/{A}  → 404 not found" || bad "B $m → ${r%% *} (expected 404)"
done
r="$(call "$TA" GET "/notes/$NA")"
[ "$(echo "${r#* }" | jq -r .body)" = "$NEW_BODY" ] && ok "A's note is unchanged after B's attempts" || bad "A's note changed"

if [ -n "$HOST" ]; then
	bold "Database: RLS on table notes"
	ssh "ubuntu@$HOST" "cd /opt/looksmax/deploy/prod && docker compose exec -T postgres psql -U postgres -d looksmax -v ON_ERROR_STOP=1 -q" <<SQL
\pset footer off
SELECT relname AS table, relrowsecurity AS rls_enabled, relforcerowsecurity AS rls_forced FROM pg_class WHERE relname = 'notes';
SELECT policyname, cmd, roles, qual AS using_expr, with_check FROM pg_policies WHERE tablename = 'notes' ORDER BY policyname;
SELECT rolname, rolbypassrls FROM pg_roles WHERE rolname = 'looksmax_app';
SELECT id AS user_b_id FROM users WHERE email = '$B_EMAIL' \\gset
BEGIN;
SET LOCAL ROLE looksmax_app;
SELECT current_user AS db_role, set_config('app.user_id', :'user_b_id', true) AS acting_as_user_b;
\\echo 'As B: SELECT A''s note'
SELECT count(*) AS rows_visible FROM notes WHERE id = '$NA';
\\echo 'As B: UPDATE A''s note'
WITH u AS (UPDATE notes SET body = 'diretas oleh B' WHERE id = '$NA' RETURNING 1) SELECT count(*) AS rows_updated FROM u;
\\echo 'As B: DELETE A''s note'
WITH d AS (DELETE FROM notes WHERE id = '$NA' RETURNING 1) SELECT count(*) AS rows_deleted FROM d;
\\echo 'As B: notes B can see (its own only)'
SELECT id, title FROM notes;
ROLLBACK;
SQL
fi

if [ "$FAILED" = 0 ]; then bold "RLS proof passed"; else bold "RLS proof FAILED"; exit 1; fi
