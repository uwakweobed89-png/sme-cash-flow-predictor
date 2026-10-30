#!/usr/bin/env bash
# Owner check against the deployed API (no local boot, no database access).
# Secrets are read silently, never printed, and never written to the repo.
# Run from anywhere: bash scripts/live-check.sh [base_url]
set -u

command -v jq >/dev/null || { echo "jq is required"; exit 1; }
command -v curl >/dev/null || { echo "curl is required"; exit 1; }

ROOT="${1:-https://sme-cash-flow-api.onrender.com}"
ROOT="${ROOT%/}"
BASE="$ROOT/api/v1"
SUPABASE_URL='https://lvuqvtcxnwneuzhcwqjy.supabase.co'

WORK="$(mktemp -d)"
HEADER_FILE="$WORK/auth.header"
PASS=0
FAIL=0

cleanup() {
  rm -rf "$WORK"
  unset SUPABASE_ANON_KEY CHECK_EMAIL CHECK_PASSWORD TOKEN BAD_TOKEN
}
trap cleanup EXIT

record() { # name, ok(0/1), detail
  if [ "$2" -eq 0 ]; then PASS=$((PASS + 1)); echo "PASS  $1"; else FAIL=$((FAIL + 1)); echo "FAIL  $1  ($3)"; fi
}

api() { # method, path, [header file; default the real token]; sets STATUS and BODY
  local method="$1" path="$2" headers="${3:-$HEADER_FILE}"
  local out
  out="$(curl -s -m 120 -w '\n%{http_code}' -X "$method" -H @"$headers" "$BASE$path")"
  STATUS="${out##*$'\n'}"
  BODY="${out%$'\n'*}"
}

echo "Target: $ROOT"
echo "--- health (first call may be slow if the service was asleep)"
HEALTH="$(curl -s -m 150 -o /dev/null -w '%{http_code} %{time_total}' "$ROOT/healthz")"
echo "healthz: ${HEALTH% *} in ${HEALTH#* }s"
[ "${HEALTH% *}" = 200 ]; record "healthz is 200" $? "got ${HEALTH% *}"
READY="$(curl -s -m 60 -o /dev/null -w '%{http_code}' "$ROOT/readyz")"
[ "$READY" = 200 ]; record "readyz is 200 (database reachable)" $? "got $READY"
[ "${HEALTH% *}" = 200 ] || { echo "Service not healthy; stopping."; exit 1; }

echo
echo "Enter values when prompted (input is hidden)."
read -rsp "Supabase anon key: " SUPABASE_ANON_KEY; echo
read -rp "Test user email: " CHECK_EMAIL
read -rsp "Test user password: " CHECK_PASSWORD; echo

echo "--- sign in"
TOKEN="$(jq -n --arg e "$CHECK_EMAIL" --arg p "$CHECK_PASSWORD" '{email:$e,password:$p}' |
  curl -s -X POST -H "apikey: $SUPABASE_ANON_KEY" -H 'Content-Type: application/json' -d @- \
    "$SUPABASE_URL/auth/v1/token?grant_type=password" | jq -r '.access_token // empty')"
if [ -z "$TOKEN" ]; then echo "Sign in failed (check email, password and anon key)."; exit 1; fi
printf 'Authorization: Bearer %s\n' "$TOKEN" >"$HEADER_FILE"
echo "token length: ${#TOKEN}"

echo "--- authentication"
api GET /me
USER_ID="$(printf '%s' "$BODY" | jq -r '.data.user_id // empty')"
[ "$STATUS" = 200 ] && [ -n "$USER_ID" ]; record "/me with a real token is 200 with a user_id" $? "status $STATUS"

# Change the FIRST character of the signature. The last base64url character carries unused bits,
# so changing it can leave the signature bytes identical and the token still valid.
SIG="${TOKEN##*.}"
FIRST="${SIG:0:1}"
if [ "$FIRST" = A ]; then SWAP=B; else SWAP=A; fi
BAD_TOKEN="${TOKEN%.*}.$SWAP${SIG:1}"
printf 'Authorization: Bearer %s\n' "$BAD_TOKEN" >"$WORK/bad.header"
api GET /me "$WORK/bad.header"
[ "$STATUS" = 401 ]; record "/me with a tampered signature is 401" $? "status $STATUS"

printf 'X-No-Auth: 1\n' >"$WORK/none.header"
api GET /me "$WORK/none.header"
[ "$STATUS" = 401 ]; record "/me with no token is 401" $? "status $STATUS"

echo "--- demo business and charts (the demo is created once per user)"
api POST /demo/business
[ "$STATUS" = 201 ] || [ "$STATUS" = 200 ]; record "POST /demo/business is 201 or 200" $? "status $STATUS"
BIZ="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
[ -n "$BIZ" ]; record "demo business id returned" $? "no id in body"
[ -n "$BIZ" ] || exit 1

api GET "/businesses/$BIZ/alerts"
COUNT="$(printf '%s' "$BODY" | jq '(.data.alerts // []) | length')"
[ "$STATUS" = 200 ]; record "alerts list is 200 ($COUNT listed)" $? "status $STATUS"

api GET "/businesses/$BIZ/charts/forecast?horizon_days=30"
STATE="$(printf '%s' "$BODY" | jq -r '.data.state // empty')"
EXPERIMENTAL="$(printf '%s' "$BODY" | jq -r '.data.experimental // empty')"
[ "$STATUS" = 200 ] && [ "$STATE" = ok ] && [ "$EXPERIMENTAL" = true ]
record "forecast chart ok and experimental" $? "status $STATUS, state $STATE"

api GET "/businesses/$BIZ/charts/categories"
SHARES="$(printf '%s' "$BODY" | jq '[.data.items[].share_bps] | add')"
[ "$STATUS" = 200 ] && [ "$SHARES" = 10000 ]; record "category shares sum to 10000" $? "status $STATUS, sum $SHARES"

echo "--- not found for strangers"
api GET "/businesses/00000000-0000-0000-0000-000000000000/alerts"
[ "$STATUS" = 404 ]; record "unknown business is 404" $? "status $STATUS"

echo
echo "RESULT: $PASS passed, $FAIL failed"
echo "Creates nothing new if the demo business already exists for this user."
[ "$FAIL" -eq 0 ]
