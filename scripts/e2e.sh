#!/usr/bin/env bash
# End-to-end check on one machine:
#   mock Tally -> seed data -> connector (mTLS) -> ingest -> Postgres (RLS)
# Verifies sync, idempotent re-run, edit/delete propagation, tenant isolation,
# rejection of an unregistered device, and revocation.
set -euo pipefail
cd "$(dirname "$0")/.."

PG=/opt/homebrew/opt/postgresql@17/bin
DEV=.dev; rm -rf "$DEV"; mkdir -p "$DEV"; chmod 700 "$DEV"
DB=agentlayer_e2e
pass() { printf '  \033[32mPASS\033[0m %s\n' "$*"; }
fail() { printf '  \033[31mFAIL\033[0m %s\n' "$*"; exit 1; }
cleanup() { kill ${MOCK_PID:-} ${INGEST_PID:-} 2>/dev/null || true; }
trap cleanup EXIT

go build -o bin/ ./cmd/...

echo "== database"
"$PG/dropdb" --if-exists "$DB"; "$PG/createdb" "$DB"
INGEST_PW=$(openssl rand -hex 16); QUERY_PW=$(openssl rand -hex 16)
export ADMIN_DATABASE_URL="postgres://$(whoami)@localhost:5432/$DB?sslmode=disable"
export INGEST_DATABASE_URL="postgres://ingest_app:$INGEST_PW@localhost:5432/$DB?sslmode=disable"
export QUERY_DATABASE_URL="postgres://query_app:$QUERY_PW@localhost:5432/$DB?sslmode=disable"
INGEST_DB_PASSWORD=$INGEST_PW QUERY_DB_PASSWORD=$QUERY_PW bin/agentctl db migrate
"$PG/psql" -q "$ADMIN_DATABASE_URL" -c "GRANT CONNECT ON DATABASE $DB TO ingest_app, query_app"

echo "== tenants, PKI, devices"
TENANT_A=$(bin/agentctl tenant add -name "Acme Traders")
TENANT_B=$(bin/agentctl tenant add -name "Other Customer")
bin/agentctl pki init -dir "$DEV/certs" -hosts localhost,127.0.0.1 >/dev/null
bin/agentctl pki device -dir "$DEV/certs" -id acme-tally-01 >/dev/null
bin/agentctl pki device -dir "$DEV/certs" -id rogue-01 >/dev/null     # signed by our CA but never registered
bin/agentctl device add -tenant "$TENANT_A" -id acme-tally-01 -cert "$DEV/certs/device-acme-tally-01.pem" >/dev/null
pass "tenant A=$TENANT_A, tenant B=$TENANT_B, device acme-tally-01 registered to A"

echo "== mock Tally + sample data"
bin/mocktally -addr 127.0.0.1:19000 -educational -utf16 >"$DEV/mock.log" 2>&1 & MOCK_PID=$!
sleep 0.5
bin/agentctl seed -tally http://127.0.0.1:19000 -company "Agent Demo Pvt Ltd" -from 2026-04-01 -to 2026-11-30 -educational 2>/dev/null

echo "== ingest"
bin/ingest -addr 127.0.0.1:18443 -ca "$DEV/certs/ca.pem" -cert "$DEV/certs/server.pem" -key "$DEV/certs/server-key.pem" >"$DEV/ingest.log" 2>&1 & INGEST_PID=$!
sleep 0.7

run_connector() { # $1 = device id
  bin/connector -once -tally http://127.0.0.1:19000 -ingest https://localhost:18443 \
    -ca "$DEV/certs/ca.pem" -cert "$DEV/certs/device-$1.pem" -key "$DEV/certs/device-$1-key.pem" \
    -state "$DEV/state-$1.json" -window 40 -throttle 0 -reconcile-every 1 2>"$DEV/connector-$1.log"
}
last_cycle() { grep '"sync cycle done"' "$DEV/connector-$1.log" | tail -1; }
sql() { "$PG/psql" -tAq "$ADMIN_DATABASE_URL" -c "$1"; }

echo "== 1. first sync"
run_connector acme-tally-01 || fail "first sync"; echo "  $(last_cycle acme-tally-01)"
V=$(sql "SELECT count(*) FROM app.records WHERE kind='voucher' AND deleted_at IS NULL")
L=$(sql "SELECT count(*) FROM app.records WHERE kind='ledger' AND deleted_at IS NULL")
[ "$V" -gt 100 ] && [ "$L" -ge 20 ] && pass "Postgres has $V vouchers, $L ledgers" || fail "counts V=$V L=$L"

echo "== 2. re-run is idempotent"
run_connector acme-tally-01 || fail "second sync"
last_cycle acme-tally-01 | grep -q '"accepted":0' && pass "second run accepted 0 records" || fail "second run changed data"

echo "== 3. edit + delete in Tally propagate"
G_EDIT=$(sql "SELECT guid FROM app.records WHERE kind='voucher' ORDER BY alter_id LIMIT 1 OFFSET 5")
G_DEL=$(sql "SELECT guid FROM app.records WHERE kind='voucher' ORDER BY alter_id LIMIT 1 OFFSET 9")
curl -fsS "http://127.0.0.1:19000/__mock/alter?company=Agent%20Demo%20Pvt%20Ltd&guid=$G_EDIT&narration=Corrected%20by%20accountant" >/dev/null
curl -fsS "http://127.0.0.1:19000/__mock/delete?company=Agent%20Demo%20Pvt%20Ltd&guid=$G_DEL" >/dev/null
run_connector acme-tally-01 || fail "third sync"
[ "$(sql "SELECT data->>'narration' FROM app.records WHERE guid='$G_EDIT'")" = "Corrected by accountant" ] && pass "edit synced" || fail "edit"
[ -n "$(sql "SELECT deleted_at FROM app.records WHERE guid='$G_DEL'")" ] && pass "delete tombstoned (row kept for audit)" || fail "delete"

echo "== 4. tenant isolation (row-level security, low-privilege role)"
A=$(bin/agentctl stats -tenant "$TENANT_A"); B=$(bin/agentctl stats -tenant "$TENANT_B"); NONE=$(bin/agentctl stats -tenant "")
echo "$A" | sed 's/^/    A: /'
echo "$B" | grep -q "no rows visible" && pass "tenant B sees none of A's data" || fail "tenant B saw: $B"
echo "$NONE" | grep -q "no rows visible" && pass "session without tenant sees nothing" || fail "unscoped saw: $NONE"
OUT=$("$PG/psql" -tAq "$QUERY_DATABASE_URL" -c "DELETE FROM app.records" 2>&1 || true)
echo "$OUT" | grep -q "permission denied" && pass "query role cannot delete" || fail "query role delete: $OUT"
OUT=$("$PG/psql" -tAq "$INGEST_DATABASE_URL" -c "SELECT count(*) FROM app.devices" 2>&1 || true)
echo "$OUT" | grep -q "permission denied" && pass "ingest role cannot read device registry" || fail "devices: $OUT"
OUT=$("$PG/psql" -tAq "$INGEST_DATABASE_URL" -c "UPDATE app.ingest_batches SET accepted=0" 2>&1 || true)
echo "$OUT" | grep -q "permission denied" && pass "audit log is append-only for ingest" || fail "audit update: $OUT"

echo "== 5. unregistered device is rejected"
if run_connector rogue-01; then fail "rogue device accepted"; fi
grep -q "not authorised" "$DEV/connector-rogue-01.log" && pass "rogue-01 (valid CA, not registered) got 403" || fail "rogue log"

echo "== 6. no client certificate is rejected at TLS"
CODE=$(curl -s -o /dev/null -w '%{http_code}' --cacert "$DEV/certs/ca.pem" https://localhost:18443/healthz || true)
[ "$CODE" = "000" ] && pass "TLS handshake refused without a device certificate" || fail "got HTTP $CODE"

echo "== 7. revocation takes effect immediately"
bin/agentctl device revoke -id acme-tally-01 >/dev/null
if run_connector acme-tally-01; then fail "revoked device accepted"; fi
grep -q "not authorised" "$DEV/connector-acme-tally-01.log" && pass "revoked device rejected on next cycle" || fail "revocation"

echo "== audit trail"
sql "SELECT kind, count(*) AS batches, sum(accepted) AS accepted, sum(tombstoned) AS tombstoned FROM app.ingest_batches GROUP BY kind ORDER BY kind" | sed 's/^/    /'
echo "ALL CHECKS PASSED"
