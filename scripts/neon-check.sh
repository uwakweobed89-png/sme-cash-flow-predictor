#!/usr/bin/env bash
# Owner check for the M5 merge gate: boots the API against Neon (migrations
# 00005 to 00007) and walks the M5 plan, Task 9 step 6.
# Secrets are read silently, never printed, and never written to the repo.
# Run from the repo root: bash scripts/neon-check.sh
set -u

command -v jq >/dev/null || { echo "jq is required"; exit 1; }
command -v curl >/dev/null || { echo "curl is required"; exit 1; }

WORK="$(mktemp -d)"
API_LOG="$WORK/api.log"
HEADER_FILE="$WORK/auth.header"
API_PID=""
PASS=0
FAIL=0
BASE="http://localhost:8080/api/v1"

cleanup() {
  [ -n "$API_PID" ] && kill "$API_PID" 2>/dev/null
  rm -rf "$WORK"
  unset DATABASE_URL MIGRATE_DATABASE_URL SUPABASE_ANON_KEY CHECK_EMAIL CHECK_PASSWORD TOKEN
}
trap cleanup EXIT

record() { # name, ok(0/1), detail
  if [ "$2" -eq 0 ]; then PASS=$((PASS + 1)); echo "PASS  $1"; else FAIL=$((FAIL + 1)); echo "FAIL  $1  ($3)"; fi
}

api() { # method, path, [body]; sets STATUS and BODY
  local method="$1" path="$2" body="${3:-}"
  local out
  if [ -n "$body" ]; then
    out="$(printf '%s' "$body" | curl -s -w '\n%{http_code}' -X "$method" -H @"$HEADER_FILE" -H 'Content-Type: application/json' -d @- "$BASE$path")"
  else
    out="$(curl -s -w '\n%{http_code}' -X "$method" -H @"$HEADER_FILE" "$BASE$path")"
  fi
  STATUS="${out##*$'\n'}"
  BODY="${out%$'\n'*}"
}

echo "Enter values when prompted (input is hidden)."
read -rsp "Neon DATABASE_URL (pooled, used for queries): " DATABASE_URL; echo
read -rsp "Neon MIGRATE_DATABASE_URL (direct, pooling OFF; Enter to skip): " MIGRATE_DATABASE_URL; echo
export MIGRATE_DATABASE_URL
[ -n "$MIGRATE_DATABASE_URL" ] || unset MIGRATE_DATABASE_URL
read -rsp "Supabase anon key: " SUPABASE_ANON_KEY; echo
read -rp "Test user email: " CHECK_EMAIL
read -rsp "Test user password: " CHECK_PASSWORD; echo
export DATABASE_URL
export SUPABASE_URL='https://lvuqvtcxnwneuzhcwqjy.supabase.co'
unset TRUST_PROXY

case "$DATABASE_URL" in
  *-pooler*) echo "queries endpoint: POOLED" ;;
  *) echo "queries endpoint: DIRECT (or host form unknown)" ;;
esac
case "${MIGRATE_DATABASE_URL:-$DATABASE_URL}" in
  *-pooler*) echo "migrations endpoint: POOLED (expect failure)" ;;
  *) echo "migrations endpoint: DIRECT (or host form unknown)" ;;
esac

echo "--- sign in"
TOKEN="$(jq -n --arg e "$CHECK_EMAIL" --arg p "$CHECK_PASSWORD" '{email:$e,password:$p}' |
  curl -s -X POST -H "apikey: $SUPABASE_ANON_KEY" -H 'Content-Type: application/json' -d @- \
    "$SUPABASE_URL/auth/v1/token?grant_type=password" | jq -r '.access_token // empty')"
if [ -z "$TOKEN" ]; then echo "Sign in failed (check email, password and anon key)."; exit 1; fi
printf 'Authorization: Bearer %s\n' "$TOKEN" >"$HEADER_FILE"
echo "token length: ${#TOKEN}"

echo "--- boot API (log kept in a temp file, migration lines shown)"
START=$(date +%s)
go run ./cmd/api >"$API_LOG" 2>&1 &
API_PID=$!
READY=1
for _ in $(seq 1 120); do
  if curl -s -o /dev/null -w '%{http_code}' http://localhost:8080/healthz | grep -q 200; then READY=0; break; fi
  kill -0 "$API_PID" 2>/dev/null || break
  sleep 1
done
echo "boot seconds: $(( $(date +%s) - START ))"
grep -iE 'goose|migrat|OK +[0-9]+_' "$API_LOG" | sed -E 's/postgres(ql)?:\/\/[^ ]*/<dsn>/g'
record "api boots against Neon" "$READY" "see last log lines below"
if [ "$READY" -ne 0 ]; then
  tail -n 15 "$API_LOG" | sed -E 's/postgres(ql)?:\/\/[^ ]*/<dsn>/g'
  exit 1
fi

echo "--- demo business"
api POST /demo/business
[ "$STATUS" = 201 ] || [ "$STATUS" = 200 ]; record "POST /demo/business is 201 (200 if repeat run)" $? "status $STATUS"
BIZ="$(printf '%s' "$BODY" | jq -r '.data.id // .id // empty')"
[ -n "$BIZ" ]; record "demo business id returned" $? "no id in body"
[ -n "$BIZ" ] || exit 1

echo "--- alerts"
api GET "/businesses/$BIZ/alerts"
ALERTS="$(printf '%s' "$BODY" | jq -c '(.data.alerts // .alerts) // []')"
COUNT="$(printf '%s' "$ALERTS" | jq 'length')"
KIND="$(printf '%s' "$ALERTS" | jq -r '.[0].kind // empty')"
[ "$STATUS" = 200 ] && [ "$COUNT" -ge 1 ] && [ "$KIND" = low_balance ]
record "one low_balance alert listed (open or acknowledged)" $? "status $STATUS, count $COUNT, kind $KIND"
ALERT="$(printf '%s' "$ALERTS" | jq -r '.[0].id // empty')"
SEVERITY="$(printf '%s' "$ALERTS" | jq -r '.[0].severity // empty')"
echo "alert severity: $(printf '%s' "$ALERTS" | jq -r '.[0].severity // "none"'), status: $(printf '%s' "$ALERTS" | jq -r '.[0].status // "none"')"

echo "--- forecast chart"
api GET "/businesses/$BIZ/charts/forecast?horizon_days=30"
D="$(printf '%s' "$BODY" | jq -c '.data // .')"
[ "$STATUS" = 200 ] && [ "$(printf '%s' "$D" | jq -r .state)" = ok ] && [ "$(printf '%s' "$D" | jq -r .experimental)" = true ]
record "forecast state ok and experimental true" $? "status $STATUS, state $(printf '%s' "$D" | jq -r .state)"
printf '%s' "$D" | jq -e '(.forecast | length) > 0 and all(.forecast[]; has("lower_kobo") and has("median_kobo") and has("upper_kobo"))' >/dev/null
record "every forecast point has lower, median, upper" $? "missing band fields"

echo "--- acknowledge"
if [ -n "$ALERT" ]; then
  api POST "/businesses/$BIZ/alerts/$ALERT/ack" "{\"expected_severity\":\"$SEVERITY\"}"
  ST="$(printf '%s' "$BODY" | jq -r '(.data.status // .status) // empty')"
  [ "$STATUS" = 200 ] && [ "$ST" = acknowledged ]
  record "ack returns 200 and acknowledged" $? "status $STATUS, alert status $ST"
else
  record "ack returns 200 and acknowledged" 1 "no alert id"
fi

echo "--- cash flow and categories"
api GET "/businesses/$BIZ/charts/cash-flow?period=month"
D="$(printf '%s' "$BODY" | jq -c '.data // .')"
[ "$STATUS" = 200 ] && [ "$(printf '%s' "$D" | jq '.periods | length')" -gt 0 ]
record "cash-flow month has periods" $? "status $STATUS"
api GET "/businesses/$BIZ/charts/categories"
D="$(printf '%s' "$BODY" | jq -c '.data // .')"
[ "$STATUS" = 200 ] && [ "$(printf '%s' "$D" | jq '.items | length')" -gt 0 ] && [ "$(printf '%s' "$D" | jq '[.items[].share_bps] | add')" = 10000 ]
record "categories non-empty, shares sum to 10000" $? "status $STATUS"

echo "--- empty business"
api POST /businesses '{"name":"Empty Check"}'
EMPTY="$(printf '%s' "$BODY" | jq -r '.data.id // .id // empty')"
if [ -n "$EMPTY" ]; then
  for route in "charts/cash-position" "charts/cash-flow?period=month" "charts/categories" "charts/forecast"; do
    api GET "/businesses/$EMPTY/$route"
    S="$(printf '%s' "$BODY" | jq -r '(.data.state // .state) // empty')"
    # the forecast chart has no run on an empty business, so no_forecast is correct there
    if [ "$route" = "charts/forecast" ]; then WANT=no_forecast; else WANT=empty; fi
    [ "$STATUS" = 200 ] && [ "$S" = "$WANT" ]
    record "empty business $route is $WANT" $? "status $STATUS, state $S"
  done
  api GET "/businesses/$EMPTY/alerts"
  [ "$STATUS" = 200 ] && [ "$(printf '%s' "$BODY" | jq '(.data.alerts // .alerts) | length')" = 0 ]
  record "empty business has no alerts" $? "status $STATUS"
else
  record "empty business created" 1 "status $STATUS"
fi

echo "--- stranger check (bad business id)"
api GET "/businesses/00000000-0000-0000-0000-000000000000/alerts"
[ "$STATUS" = 404 ]; record "unknown business is 404" $? "status $STATUS"

echo
echo "RESULT: $PASS passed, $FAIL failed"
echo "Left in Neon: the demo business, an 'Empty Check' business, and their data."
[ "$FAIL" -eq 0 ]
