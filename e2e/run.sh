#!/usr/bin/env bash
# Runs the browser suites against a fresh server: builds trader, starts it on
# an empty database with a test account, runs each suite in headless Chrome
# and prints a tally. Everything lives in a temporary directory, removed at
# the end unless E2E_KEEP=1. Needs Node and Chrome.
#
# The server runs offline: prices are synthetic (trader -markets synthetic),
# the calendar comes from e2e/fixtures.mjs, and a proxy that refuses every
# connection stands in for the internet, so a run does not depend on what the
# market did or on any provider answering. E2E_MARKETS=live runs on the real
# providers instead, online.
#
#   ./e2e/run.sh                 # every suite
#   ./e2e/run.sh demo journal    # some suites
#
# Settings: E2E_PORT (18750; fixtures on the next port), E2E_CHROME (macOS
# Chrome), E2E_MARKETS (synthetic), E2E_KEEP.
set -uo pipefail
cd "$(dirname "$0")/.."

# The order matters: journal reads the demo trade demo leaves behind.
ALL="demo journal trials funded figures backtest excel_import journal_calendar prop chart_layers tabs_dashboard tradingview navigation focus alerts guide layouts sidebar phone push phone_touch news account guest steps look legible english rules chart_fit drawing replay"
SUITES="${*:-$ALL}"
# E2E_SHARD=k runs line k of e2e/shards.txt instead: CI's parallel jobs.
if [ -n "${E2E_SHARD:-}" ]; then
  lines=$(grep -v '^#' e2e/shards.txt)
  for s in $ALL; do
    echo "$lines" | grep -qw -- "$s" || { echo "e2e/shards.txt: $s hiçbir satırda yok"; exit 1; }
  done
  # A line with no job to run it would be skipped without a word.
  n=$(echo "$lines" | grep -c .)
  [ "${E2E_SHARDS:-$n}" = "$n" ] || { echo "e2e/shards.txt $n satır, iş sayısı $E2E_SHARDS: ci.yml ile eşitle"; exit 1; }
  SUITES=$(echo "$lines" | sed -n "${E2E_SHARD}p")
  [ -n "$SUITES" ] || { echo "e2e/shards.txt: $E2E_SHARD. satır yok"; exit 1; }
fi

PORT="${E2E_PORT:-18750}"
export E2E_TMP="${E2E_TMP:-$(mktemp -d "${TMPDIR:-/tmp}/trader-e2e.XXXXXX")}"
export E2E_BASE="http://127.0.0.1:$PORT"
export E2E_EMAIL="e2e@example.com"
export E2E_PASSWORD="e2e-test-sifre-uzun-4417"

say() { printf '\033[1m%s\033[0m\n' "$*"; }

say "derleniyor"
go build -o "$E2E_TMP/trader" ./cmd/trader || exit 1
mkdir -p "$E2E_TMP/db"
FIXTURES=$((PORT + 1))
node e2e/fixtures.mjs "$FIXTURES" > "$E2E_TMP/fixtures.log" 2>&1 &
FPID=$!
disown "$FPID" # stopped by cleanup; no "Terminated" line for it
if [ "${E2E_MARKETS:-synthetic}" = live ]; then
  "$E2E_TMP/trader" -addr "127.0.0.1:$PORT" -db "$E2E_TMP/db/trader.db" -backup-every 0 > "$E2E_TMP/server.log" 2>&1 &
else
  # Loopback is never proxied: the fixtures stay reachable. So are the push
  # services, whose round trip to the browser the push suite checks; nothing
  # else is.
  HTTP_PROXY=http://127.0.0.1:1 HTTPS_PROXY=http://127.0.0.1:1 \
  NO_PROXY=fcm.googleapis.com,push.services.mozilla.com,push.apple.com,notify.windows.com \
    "$E2E_TMP/trader" -addr "127.0.0.1:$PORT" -db "$E2E_TMP/db/trader.db" -backup-every 0 \
    -markets synthetic -calendar-url "http://127.0.0.1:$FIXTURES/calendar.xml" \
    -prop-pages "http://127.0.0.1:$FIXTURES/pages" > "$E2E_TMP/server.log" 2>&1 &
fi
PID=$!
cleanup() {
  kill "$PID" "$FPID" 2>/dev/null
  pkill -f "user-data-dir=$E2E_TMP" 2>/dev/null
  if [ "${E2E_KEEP:-}" = 1 ]; then echo "kayıtlar: $E2E_TMP"; else rm -rf "$E2E_TMP"; fi
}
trap cleanup EXIT

for _ in $(seq 60); do [ -S "$E2E_TMP/db/admin.sock" ] && break; sleep 0.5; done
[ -S "$E2E_TMP/db/admin.sock" ] || { echo "sunucu açılmadı"; tail -20 "$E2E_TMP/server.log"; exit 1; }
printf '%s\n%s\n' "$E2E_PASSWORD" "$E2E_PASSWORD" |
  "$E2E_TMP/trader" user add --email "$E2E_EMAIL" --admin --socket "$E2E_TMP/db/admin.sock" > /dev/null || exit 1
say "sunucu hazır: $E2E_BASE"

failed=0
for s in $SUITES; do
  out="$E2E_TMP/out_$s.txt"
  # A suite that hangs is stopped after seven minutes and counted as failed.
  perl -e 'alarm 420; exec @ARGV' node "e2e/$s.mjs" > "$out" 2>&1
  code=$?
  pkill -f "user-data-dir=$E2E_TMP" 2>/dev/null
  ok=$(grep -c '^✓' "$out"); bad=$(grep -c '^✗' "$out")
  stopped=""
  if [ "$code" -ne 0 ] && [ "$bad" -eq 0 ]; then
    bad=1
    stopped="durdu (çıkış $code), son geçen adım: $(grep '^· ' "$out" | tail -1 | cut -c3-)"
  fi
  printf '%-16s %3d ✓ %3d ✗\n' "$s" "$ok" "$bad"
  grep '^✗' "$out" | head -3 | sed 's/^/    /'
  [ -n "$stopped" ] && echo "    $stopped"
  [ "$bad" -eq 0 ] || failed=1
done
exit $failed
