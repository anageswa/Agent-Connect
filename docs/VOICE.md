# Voice input

There's a mic button in **Ask** and in **Draft an entry**. Whatever is said
goes into the text box for the user to check, and only then is it sent. Nothing
is asked or drafted straight from speech.

## Two ways to turn speech into text

| Mode | When | Privacy | Cost |
|---|---|---|---|
| **Browser** (default) | `WEB_STT_URL` not set | Chrome sends the audio to Google, Safari to Apple | Free |
| **Self-hosted** | `WEB_STT_URL` set | Audio goes to our own server only. It's not stored. | Our server |

Set `WEB_VOICE_BROWSER=0` to turn the browser mode off, for example for a
customer who doesn't allow audio to leave our infrastructure. With neither mode
available, the mic button is hidden.

### How self-hosted works

1. The page records up to 60 seconds of audio (Opus/WebM, or MP4 on Safari).
2. It posts the clip to `POST /api/voice/transcribe`.
3. The web server checks the file really is audio and limits each user's rate.
4. It forwards the clip to the speech server, using the same request format as
   OpenAI's `/v1/audio/transcriptions`.

The request includes the company's customer, supplier and bank ledger names as
a hint, so "Sharma Traders" comes back spelt the way Tally has it.

Without the hint, the small model heard "How much does Sharma Traders owe us?"
as "How much does Shama trade as oars?". With it, the text was exact.

Names that come back in Tamil or Devanagari script ("சர்மா", "शर्मा") are
matched to the English ledger names by `books.MatchLedgerSpoken`.

## Open-source models we can host on DigitalOcean

Recommended server: **[Speaches](https://github.com/speaches-ai/speaches)**,
formerly faster-whisper-server.
- It's MIT-licensed and runs in Docker.
- It answers the same API we call, so switching models is a config change.
- It runs Whisper models through faster-whisper, on CPU or GPU.

### Measured on our test clips

The clips were synthetic Tamil, Hindi and English questions read by macOS
voices. We ran int8 on CPU, on an Apple M3 with 4 threads, as a stand-in for a
CPU droplet.

| Model | 4-second clip takes | Tamil | Hindi | English |
|---|---|---|---|---|
| `small` | **2.5–4.6 s** | Good. Names come back in Tamil script, which `MatchLedgerSpoken` handles. | Good | Exact |
| `large-v3-turbo` | 12–18 s | Garbled 2 of 3 clips: it repeated digits ("1-2-1-2-1-1…") | Exact | Exact |

What we take from this:
- On a **CPU droplet**, use `small`. Turbo is too slow without a GPU, and it
  went wrong on Tamil in our test.
- These were synthetic voices. Before choosing for real customers, record
  about 50 real owner questions in Tamil and Hindi, with shop noise and
  code-mixing, and compare the models on those.

### Options, cheapest first

1. **CPU droplet + Speaches + `Systran/faster-whisper-small`**
   - Enough for a pilot: about 3 s per question, one question at a time per
     core.
   - Use a CPU-optimised droplet with 4–8 vCPUs.
   - No GPU needed.
2. **GPU droplet (RTX 4000 Ada, $0.76/hour on demand) + Speaches +
   `large-v3`**
   - Better accuracy, and well under a second per question.
   - Always on, that's roughly $550 a month. Billing is per second with a
     5-minute minimum, and a powered-off droplet still bills until it's
     destroyed.
3. **AI4Bharat IndicConformer (MIT licence)**
   - Trained for 22 Indian languages, including Tamil and Hindi.
   - Reported to beat Whisper on Indian-language benchmarks.
   - It isn't a Whisper model, so it needs a small wrapper that exposes the
     same `/v1/audio/transcriptions` endpoint. It also outputs only the
     native script, which `MatchLedgerSpoken` already handles.
   - Worth it once Tamil accuracy matters more than setup time.

### Deploying option 1

1. On the droplet, keep Speaches on the private VPC network only:

   ```sh
   docker run -d --name speaches --restart unless-stopped \
     -p 10.0.0.5:8000:8000 -v hf-cache:/home/ubuntu/.cache/huggingface \
     ghcr.io/speaches-ai/speaches:latest-cpu   # check the current tag
   ```

2. Download the model once:

   ```sh
   curl -X POST http://10.0.0.5:8000/v1/models/Systran/faster-whisper-small
   ```

3. Point the web server at it:

   ```sh
   WEB_STT_URL=http://10.0.0.5:8000 WEB_STT_MODEL=Systran/faster-whisper-small
   ```

4. If you put an API-key proxy in front, also set `WEB_STT_KEY_FILE`.

Firewall: only the web server may reach port 8000. The speech server needs no
internet access after the model has downloaded.

## Local development

Use `scripts/stt-dev.py`, which runs faster-whisper behind the same API with no
Docker:

```sh
python3 -m venv .stt && .stt/bin/pip install faster-whisper "av<16"
.stt/bin/python scripts/stt-dev.py --model small --port 8001
WEB_STT_URL=http://127.0.0.1:8001 WEB_STT_MODEL=small ./scripts/demo.sh
```

`node scripts/tests/ui-voice.mjs <clips-dir>` plays WAV files through
Chrome's fake microphone and checks the whole path:

- English, Tamil and Hindi questions, and a dictated entry
- the text isn't sent automatically
- non-audio uploads are refused
