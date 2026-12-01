#!/usr/bin/env bash
# Sets up a persistent dev environment on this Mac and builds a bundle for the
# Windows laptop that runs Tally:
#   .dev-env/            database URLs (0600), certs, logs
#   dist/windows-bundle/ connector.exe, agentctl.exe, CA, device cert+key, run script
# Re-running keeps the existing database, tenant and certificates.
set -euo pipefail
cd "$(dirname "$0")/.."
PG=/opt/homebrew/opt/postgresql@17/bin
ENV=.dev-env; mkdir -p "$ENV"; chmod 700 "$ENV"
DB=agentlayer
DEVICE=${DEVICE:-laptop-tally-01}
LAN_IP=$(ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null || echo 127.0.0.1)

go build -o bin/ ./cmd/...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/windows-bundle/connector.exe ./cmd/connector
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/windows-bundle/agentctl.exe ./cmd/agentctl

if [ ! -f "$ENV/env" ]; then
  "$PG/createdb" "$DB" 2>/dev/null || true
  INGEST_PW=$(openssl rand -hex 16); QUERY_PW=$(openssl rand -hex 16)
  umask 077
  cat >"$ENV/env" <<EOF
export ADMIN_DATABASE_URL="postgres://$(whoami)@localhost:5432/$DB?sslmode=disable"
export INGEST_DATABASE_URL="postgres://ingest_app:$INGEST_PW@localhost:5432/$DB?sslmode=disable"
export QUERY_DATABASE_URL="postgres://query_app:$QUERY_PW@localhost:5432/$DB?sslmode=disable"
EOF
  . "$ENV/env"
  INGEST_DB_PASSWORD=$INGEST_PW QUERY_DB_PASSWORD=$QUERY_PW bin/agentctl db migrate
  "$PG/psql" -q "$ADMIN_DATABASE_URL" -c "GRANT CONNECT ON DATABASE $DB TO ingest_app, query_app"
  bin/agentctl tenant add -name "Dev Tenant" >"$ENV/tenant_id"
  bin/agentctl pki init -dir "$ENV/certs" -hosts "localhost,127.0.0.1,$LAN_IP,$(hostname)"
  bin/agentctl pki device -dir "$ENV/certs" -id "$DEVICE"
  bin/agentctl device add -tenant "$(cat "$ENV/tenant_id")" -id "$DEVICE" -cert "$ENV/certs/device-$DEVICE.pem"
fi
. "$ENV/env"

B=dist/windows-bundle
cp "$ENV/certs/ca.pem" "$ENV/certs/device-$DEVICE.pem" "$ENV/certs/device-$DEVICE-key.pem" "$B/"
cat >"$B/run-connector.ps1" <<EOF
# Run on the Windows PC where TallyPrime is running with its XML server on port 9000.
\$ErrorActionPreference = "Stop"
Set-Location \$PSScriptRoot
# Lock the device key down to the current user (it is this PC's identity).
icacls "device-$DEVICE-key.pem" /inheritance:r /grant:r "\$(\$env:USERNAME):(R)" | Out-Null
.\connector.exe -tally http://127.0.0.1:9000 -ingest https://$LAN_IP:8443 \`
  -ca ca.pem -cert device-$DEVICE.pem -key device-$DEVICE-key.pem \`
  -state connector-state.json -interval 2m @args
EOF
cat >"$B/seed-tally.ps1" <<'EOF'
# Loads sample ledgers and vouchers into the open TallyPrime company.
# Usage: .\seed-tally.ps1 "Exact Company Name"
param([Parameter(Mandatory=$true)][string]$Company)
Set-Location $PSScriptRoot
.\agentctl.exe seed -tally http://127.0.0.1:9000 -company $Company -from 2026-04-01 -educational
EOF
(cd dist && rm -f windows-bundle.zip && zip -qr windows-bundle.zip windows-bundle)

pkill -f "bin/ingest -addr :8443" 2>/dev/null || true
nohup bin/ingest -addr :8443 -ca "$ENV/certs/ca.pem" -cert "$ENV/certs/server.pem" -key "$ENV/certs/server-key.pem" >"$ENV/ingest.log" 2>&1 &
sleep 0.7
echo
echo "ingest running on https://$LAN_IP:8443 (log: $ENV/ingest.log)"
echo "tenant: $(cat "$ENV/tenant_id")   device: $DEVICE"
echo "bundle: $(pwd)/dist/windows-bundle.zip"
