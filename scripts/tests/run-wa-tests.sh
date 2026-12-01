#!/usr/bin/env bash
# WhatsApp end-to-end tests against a fresh demo and the mock Graph API.
# The bill-photo step makes one Claude vision call (a few cents; needs ANTHROPIC_API_KEY).
set -euo pipefail
cd "$(dirname "$0")/../.."
T=$(mktemp -d)
node scripts/tests/graphmock.mjs "$T/wa-sent.jsonl" scripts/tests/fixtures & GM=$!
export WA_ACCESS_TOKEN=test-access WA_API_BASE=http://127.0.0.1:19900 WA_APP_SECRET=test-app-secret \
       WA_PHONE_NUMBER_ID=1234567890 WA_VERIFY_TOKEN=test-verify WEB_PUBLIC_URL=${WEB_PUBLIC_URL:-http://127.0.0.1:8080}
./scripts/demo.sh >"$T/demo.log" 2>&1 & DEMO=$!
trap 'kill $GM $DEMO 2>/dev/null; pkill -P $DEMO 2>/dev/null || true' EXIT
for _ in $(seq 1 60); do curl -s -o /dev/null http://127.0.0.1:8080/ && break; sleep 2; done; sleep 3
node scripts/tests/wa-e2e.mjs "$T/wa-sent.jsonl"
