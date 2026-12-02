#!/usr/bin/env bash
# Push notification tests against a fresh demo and a mock push service. No AI calls.
# Usage: scripts/tests/run-push-tests.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
T=$(mktemp -d)
export WEB_PUSH_TEST_ORIGIN=http://127.0.0.1:19901 WEB_VAPID_KEY_FILE="$T/vapid.pem"
./scripts/demo.sh >"$T/demo.log" 2>&1 & DEMO=$!
trap 'pkill -P $DEMO 2>/dev/null; kill $DEMO 2>/dev/null || true' EXIT
for _ in $(seq 1 60); do curl -s -o /dev/null http://127.0.0.1:8080/ && break; sleep 2; done; sleep 3
node scripts/tests/push-e2e.mjs
