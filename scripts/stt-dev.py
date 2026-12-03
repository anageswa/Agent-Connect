"""A tiny OpenAI-compatible speech-to-text server for local development.

It answers POST /v1/audio/transcriptions the way Speaches (the production
choice, see docs/VOICE.md) does, using faster-whisper on the CPU, so the web
app's voice input can be tried without Docker or a GPU.

    python3 -m venv .stt && .stt/bin/pip install faster-whisper "av<16"
    .stt/bin/python scripts/stt-dev.py --model small --port 8001
    WEB_STT_URL=http://127.0.0.1:8001 WEB_STT_MODEL=small ./scripts/demo.sh

Listens on 127.0.0.1 only. Not for production: one request at a time, no auth.
"""
import argparse, email.parser, email.policy, json, os, sys, tempfile, time
from http.server import BaseHTTPRequestHandler, HTTPServer

from faster_whisper import WhisperModel

ap = argparse.ArgumentParser()
ap.add_argument("--model", default="small", help="tiny, base, small, medium, large-v3, large-v3-turbo or a CTranslate2 model path")
ap.add_argument("--port", type=int, default=8001)
args = ap.parse_args()
print(f"loading {args.model}…", file=sys.stderr)
model = WhisperModel(args.model, device="cpu", compute_type="int8")


class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/v1/audio/transcriptions":
            return self.reply(404, {"error": "not found"})
        n = int(self.headers.get("Content-Length", 0))
        if n > 25 << 20:
            return self.reply(413, {"error": "too large"})
        raw = self.rfile.read(n)
        msg = email.parser.BytesParser(policy=email.policy.HTTP).parsebytes(
            b"Content-Type: " + self.headers["Content-Type"].encode() + b"\r\n\r\n" + raw)
        fields, audio = {}, None
        for part in msg.iter_parts():
            name = part.get_param("name", header="content-disposition")
            if name == "file":
                audio = part.get_payload(decode=True)
            else:
                fields[name] = part.get_content().strip()
        if not audio:
            return self.reply(400, {"error": "no file"})
        with tempfile.NamedTemporaryFile(suffix=".audio", delete=False) as f:
            f.write(audio)
        t0 = time.time()
        try:
            segs, info = model.transcribe(f.name, language=fields.get("language") or None,
                                          initial_prompt=fields.get("prompt") or None, temperature=0, vad_filter=True)
            text = " ".join(s.text.strip() for s in segs)
        finally:
            os.unlink(f.name)
        print(f"{info.language} {info.duration:.1f}s audio in {time.time() - t0:.1f}s: {text}", file=sys.stderr)
        self.reply(200, {"text": text})

    def reply(self, code, obj):
        body = json.dumps(obj, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


HTTPServer(("127.0.0.1", args.port), Handler).serve_forever()
