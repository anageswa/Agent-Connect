#!/usr/bin/env bash
# Records the dark-mode feature walk-through for each form factor and language, each against a
# freshly started demo, and writes MP4s. Usage: scripts/demo-videos.sh [out-dir] [devices] [langs]
#   e.g. scripts/demo-videos.sh ~/Movies/agentlayer "phone tablet laptop" "en ta"
set -euo pipefail
cd "$(dirname "$0")/.."
OUT=${1:-$HOME/Documents/agentlayer-demo-videos}; DEVS=${2:-"phone tablet laptop"}; LANGS=${3:-"en ta"}
mkdir -p "$OUT"; WORK=$(mktemp -d)
stopdemo() { pkill -f "scripts/demo.sh" 2>/dev/null || true; pkill -f "bin/(web|ingest|connector|mocktally)" 2>/dev/null || true; sleep 2; }
startdemo() { stopdemo; (SHOW_COST=1 ./scripts/demo.sh >"$WORK/demo.log" 2>&1 &)
  for _ in $(seq 1 90); do curl -s -o /dev/null http://127.0.0.1:8080/ && break; sleep 2; done; sleep 4; }
# The voice scene plays a spoken question through Chrome's fake microphone. It needs a speech
# server (WEB_STT_URL, e.g. scripts/stt-dev.py) and macOS `say` to make the clips; skipped otherwise.
clip() { [ -n "${WEB_STT_URL:-}" ] && command -v say >/dev/null || return 0
  local f="$WORK/ask-$1.wav"
  case $1 in ta) say -v Vani -o "$WORK/ask.aiff" "ஐயர் அண்ட் சன்ஸ் எவ்வளவு பாக்கி தரணும்?";; *) say -v Rishi -o "$WORK/ask.aiff" "How much do Iyer and Sons owe us?";; esac
  ffmpeg -loglevel error -y -i "$WORK/ask.aiff" -ar 48000 -ac 1 "$f"; echo "$f"; }
for d in $DEVS; do for l in $LANGS; do
  startdemo
  node scripts/make-samples.mjs >/dev/null 2>&1 || true # the bank statement follows today's demo books
  F="$WORK/$d-$l"; node scripts/demo-video.mjs "$F" "$d" "$l" $(clip "$l")
  ffmpeg -loglevel error -y -f concat -safe 0 -i "$F/frames.txt" -vf "scale=trunc(iw/2)*2:trunc(ih/2)*2,fps=30" \
    -c:v libx264 -preset slow -crf 20 -pix_fmt yuv420p -movflags +faststart "$OUT/agentlayer-$d-$l-dark.mp4"
  rm -rf "$F"; echo "wrote $OUT/agentlayer-$d-$l-dark.mp4"
done; done
startdemo; echo "demo left running at http://127.0.0.1:8080"
