#!/usr/bin/env bash
# One-command end-to-end demo on this Mac:
#   mock Tally (seeded) <-> connector (mTLS, posting on) <-> ingest -> Postgres (RLS) <- web app (AI: Claude by default, see docs/AI-MODELS.md)
# Open http://127.0.0.1:8080 and sign in as rahul@acme.test (owner) or priya@acme.test (accountant).
# Env: ANTHROPIC_API_KEY (optional: enables Claude), AI_CONFIG (optional: other providers per role, docs/AI-MODELS.md), SHOW_COST=1 (optional: show AI cost on answers).
set -euo pipefail
cd "$(dirname "$0")/.."
KEYFILE="$HOME/.agentlayer/anthropic_api_key"
if [ -z "${ANTHROPIC_API_KEY:-}" ] && [ -f "$KEYFILE" ]; then
  if [ "$(stat -f '%Lp' "$KEYFILE")" != "600" ]; then echo "refusing $KEYFILE: permissions must be 600 (chmod 600 it)"; exit 1; fi
  ANTHROPIC_API_KEY=$(tr -d '[:space:]' < "$KEYFILE"); export ANTHROPIC_API_KEY
fi
PG=/opt/homebrew/opt/postgresql@17/bin
D=.demo; rm -rf "$D"; mkdir -p "$D"; chmod 700 "$D"
DB=agentlayer_demo
PIDS=()
cleanup() { for p in "${PIDS[@]:-}"; do kill "$p" 2>/dev/null || true; done; }
trap cleanup EXIT INT TERM

go build -o bin/ ./cmd/...
"$PG/dropdb" --if-exists "$DB" 2>/dev/null; "$PG/createdb" "$DB"
IPW=$(openssl rand -hex 16); QPW=$(openssl rand -hex 16); WPW=$(openssl rand -hex 16)
export ADMIN_DATABASE_URL="postgres://$(whoami)@localhost:5432/$DB?sslmode=disable"
export INGEST_DATABASE_URL="postgres://ingest_app:$IPW@localhost:5432/$DB?sslmode=disable"
export QUERY_DATABASE_URL="postgres://query_app:$QPW@localhost:5432/$DB?sslmode=disable"
export WEB_DATABASE_URL="postgres://web_app:$WPW@localhost:5432/$DB?sslmode=disable"
INGEST_DB_PASSWORD=$IPW QUERY_DB_PASSWORD=$QPW WEB_DB_PASSWORD=$WPW bin/agentctl db migrate >/dev/null
"$PG/psql" -q "$ADMIN_DATABASE_URL" -c "GRANT CONNECT ON DATABASE $DB TO ingest_app, query_app, web_app"

TENANT=$(bin/agentctl tenant add -name "Acme Traders")
bin/agentctl settings set -tenant "$TENANT" -budget-usd 2 >/dev/null
USER_PASSWORD=demo-owner-pass      bin/agentctl user add -tenant "$TENANT" -email rahul@acme.test -name "Rahul (Owner)" -role owner >/dev/null
USER_PASSWORD=demo-accountant-pass bin/agentctl user add -tenant "$TENANT" -email priya@acme.test -name "Priya (Accountant)" -role accountant >/dev/null
bin/agentctl pki init -dir "$D/certs" -hosts localhost,127.0.0.1 >/dev/null
bin/agentctl pki device -dir "$D/certs" -id acme-tally-01 >/dev/null
bin/agentctl device add -tenant "$TENANT" -id acme-tally-01 -cert "$D/certs/device-acme-tally-01.pem" >/dev/null

# Two companies: an Indian one (rupees, GST) and a UAE one (dirhams, 5% VAT). The country set in Tally decides which rules the app uses.
bin/mocktally -addr 127.0.0.1:19100 -educational=false -utf16 -companies "Agent Demo Pvt Ltd,Bayan Trading LLC" \
  -company-settings "Bayan Trading LLC=United Arab Emirates" >"$D/mocktally.log" 2>&1 & PIDS+=($!)
sleep 0.5
bin/agentctl seed -tally http://127.0.0.1:19100 -company "Agent Demo Pvt Ltd" -from 2026-04-01 -educational=false 2>/dev/null | tail -1
bin/agentctl seed -tally http://127.0.0.1:19100 -company "Bayan Trading LLC" -profile uae -from 2026-04-01 -educational=false 2>/dev/null | tail -1

bin/ingest -addr 127.0.0.1:18543 -ca "$D/certs/ca.pem" -cert "$D/certs/server.pem" -key "$D/certs/server-key.pem" >"$D/ingest.log" 2>&1 & PIDS+=($!)
sleep 0.6
bin/connector -tally http://127.0.0.1:19100 -ingest https://localhost:18543 -ca "$D/certs/ca.pem" \
  -cert "$D/certs/device-acme-tally-01.pem" -key "$D/certs/device-acme-tally-01-key.pem" -state "$D/connector-state.json" \
  -interval 10s -jitter 1s -throttle 20ms -reconcile-every 6 -enable-posting -approvers "$D/approvers.json" -max-amount 500000 \
  >"$D/connector.log" 2>&1 & PIDS+=($!)

COST_FLAG=""; [ "${SHOW_COST:-0}" = "1" ] && COST_FLAG="-show-cost"
# WEB_PUBLIC_URL: address used in WhatsApp approval and statement links (hosted demo: https://demo.contextmemory.co).
# Push notifications: the VAPID key is kept outside .demo so browsers stay subscribed across demo restarts.
# WhatsApp (optional): set WA_APP_SECRET, WA_VERIFY_TOKEN, WA_ACCESS_TOKEN, WA_PHONE_NUMBER_ID (and WA_API_BASE for a mock) to enable.
WEB_VAPID_KEY_FILE="${WEB_VAPID_KEY_FILE:-$HOME/.agentlayer/demo-vapid.pem}" \
WEB_PUBLIC_URL="${WEB_PUBLIC_URL:-http://127.0.0.1:8080}" WEB_DATA_KEY=$(openssl rand -hex 32) WEB_SESSION_SECRET=$(openssl rand -hex 32) bin/web -addr 127.0.0.1:8080 $COST_FLAG -demo-approvers-file "$D/approvers.json" >"$D/web.log" 2>&1 & PIDS+=($!)

for i in $(seq 1 30); do grep -q '"sync cycle done"' "$D/connector.log" 2>/dev/null && break; sleep 0.5; done
echo
echo "  Demo running →  http://127.0.0.1:8080"
echo "  Owner:       rahul@acme.test / demo-owner-pass       (approves & signs entries)"
echo "  Accountant:  priya@acme.test / demo-accountant-pass  (drafts entries)"
for _ in $(seq 1 20); do grep -qE '"AI enabled"|AI off' "$D/web.log" 2>/dev/null && break; sleep 0.5; done
echo "  AI:          $(grep -o '"msg":"AI enabled".*' "$D/web.log" | head -1 | sed -E 's/"msg":"AI enabled",//; s/[{}"]//g' || true)$(grep -q '"AI enabled"' "$D/web.log" || echo 'off (set ANTHROPIC_API_KEY, or AI_CONFIG for other providers)')"
echo "  Cost display: $([ -n "$COST_FLAG" ] && echo on || echo off)"
echo "  Logs:        $D/{web,ingest,connector,mocktally}.log      Ctrl-C to stop"
wait
