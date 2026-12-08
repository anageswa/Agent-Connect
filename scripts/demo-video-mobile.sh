#!/usr/bin/env bash
# Records the narrated phone walk-through of the UAE demo company (AED, 5% VAT; English, switching
# to Arabic halfway) against the
# running demo and writes an MP4 with an English voice-over.
# Usage: scripts/demo-video-mobile.sh [out-dir] [android|iphone ...]
#   e.g. scripts/demo-video-mobile.sh ~/Movies/agentlayer "android iphone"
# Needs: the demo running (scripts/demo.sh), Chrome, ffmpeg, macOS `say` (voice: VO_VOICE, default Samantha, a neutral US accent).
# The demo answers some questions and reads one bill with AI, so each run costs a few cents.
set -euo pipefail
cd "$(dirname "$0")/.."
OUT=${1:-$HOME/Documents/agentlayer-demo-videos}; DEVS=${2:-android}
mkdir -p "$OUT"
curl -sf -o /dev/null http://127.0.0.1:8080/ || { echo "start the demo first: scripts/demo.sh"; exit 1; }
node scripts/make-samples-uae.mjs >/dev/null # the UAE bill and the Emirates NBD statement, built from today's demo books
for d in $DEVS; do
  W=$(mktemp -d)
  node scripts/demo-video-mobile.mjs "$W" "$d"
  # Narration: each clip delayed to the moment its scene started, then mixed over the screen recording.
  args=(); filt=""; i=1
  while IFS=$'\t' read -r f at; do
    args+=(-i "$f"); ms=$(awk -v a="$at" 'BEGIN{printf "%d", a*1000}')
    filt+="[$i:a]aresample=48000,adelay=${ms}|${ms}[a$i];"; i=$((i+1))
  done < <(node -e 'for (const v of require(process.argv[1])) console.log(v.file + "\t" + v.at)' "$W/voiceover.json")
  mix=""; for ((k=1; k<i; k++)); do mix+="[a$k]"; done
  ffmpeg -loglevel error -y -f concat -safe 0 -i "$W/frames.txt" "${args[@]}" \
    -filter_complex "${filt}${mix}amix=inputs=$((i-1)):normalize=0:dropout_transition=0,aformat=channel_layouts=stereo[aout]" \
    -map 0:v -map "[aout]" -vf "scale=1080:-2,fps=30" -c:v libx264 -preset slow -crf 20 -pix_fmt yuv420p \
    -c:a aac -b:a 160k -movflags +faststart "$OUT/agentlayer-mobile-$d-en-ar.mp4"
  ls "$W"/fail-*.png >/dev/null 2>&1 && cp "$W"/fail-*.png "$OUT/" && echo "some scenes failed: see $OUT/fail-*.png"
  rm -rf "$W"; echo "wrote $OUT/agentlayer-mobile-$d-en-ar.mp4"
done
