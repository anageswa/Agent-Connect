#!/usr/bin/env bash
# Web API (31 checks) and feature-parity (30 checks) tests against a running demo.
# Parity reads one bill with Claude vision (a few cents) and needs ANTHROPIC_API_KEY.
# Usage: scripts/tests/run-web-tests.sh            (starts the demo itself)
set -euo pipefail
cd "$(dirname "$0")/../.."
T=$(mktemp -d); cp scripts/tests/fixtures/bill-ganesh.png "$T/"
node scripts/tests/graphmock.mjs "$T/wa-sent.jsonl" & GM=$!
export WA_ACCESS_TOKEN=test-access WA_API_BASE=http://127.0.0.1:19900 WA_APP_SECRET=test-app-secret \
       WA_PHONE_NUMBER_ID=1234567890 WA_VERIFY_TOKEN=test-verify
./scripts/demo.sh >"$T/demo.log" 2>&1 & DEMO=$!
trap 'kill $GM $DEMO 2>/dev/null; pkill -P $DEMO 2>/dev/null || true' EXIT
for _ in $(seq 1 60); do curl -s -o /dev/null http://127.0.0.1:8080/ && break; sleep 2; done; sleep 3
echo "== web API"; node scripts/tests/e2e-web.mjs "$T"
echo "== feature parity"; node scripts/tests/parity.mjs "$T"
