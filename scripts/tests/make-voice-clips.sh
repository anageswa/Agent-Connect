#!/usr/bin/env bash
# Makes the spoken test questions for ui-voice.mjs with macOS voices (Rishi,
# Vani, Lekha). Usage: scripts/tests/make-voice-clips.sh <out-dir>
set -euo pipefail
OUT=${1:?out dir}; mkdir -p "$OUT"
say -v Rishi -o "$OUT/en.aiff" "How much does Sharma Traders owe us?"
say -v Vani  -o "$OUT/ta.aiff" "ஷர்மா டிரேடர்ஸ் எவ்வளவு பாக்கி தரணும்?"
say -v Lekha -o "$OUT/hi.aiff" "इस महीने की बिक्री कितनी है?"
say -v Rishi -o "$OUT/draft.aiff" "Paid twelve thousand five hundred to Om Logistics from HDFC"
for f in en ta hi draft; do ffmpeg -loglevel error -y -i "$OUT/$f.aiff" -ar 48000 -ac 1 "$OUT/$f.wav"; rm "$OUT/$f.aiff"; done
echo "clips in $OUT"
