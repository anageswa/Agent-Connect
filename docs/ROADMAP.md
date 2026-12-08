# AgentLayer roadmap and research notes

Open work, with notes on how to do each item, plus a record of what has already been researched, so later updates build on it instead of starting over.

Last updated: 1 Dec 2026. Status: ✅ done · 🔜 next · 📋 planned · ⏸ paused · 👤 owner task (not code).

---

## 0. Owner tasks (outside the code)

| | Task | Notes |
|---|---|---|
| 👤 | **Rotate the Anthropic API key** | A key was once pasted into a chat. Create a new one in the Anthropic console, revoke the old one, and save the new one at `~/.agentlayer/anthropic_api_key` (mode 600). |
| 👤 | Test on real TallyPrime (Windows laptop) | See §1.1 for exactly what to check. |
| 👤 | Native Tamil speaker reviews the translations | `internal/i18n/i18n.go` (server) and `internal/web/static/i18n.js` (browser). |
| 👤 | WhatsApp Business account | Meta Business verification, a phone number, and a permanent access token; set the `WA_*` variables (see README). |
| 👤 | Push notifications in production | Set `WEB_VAPID_KEY_FILE` to a path that survives deploys (the key is created on first start; losing it means every device must turn notifications on again). Optionally set `WEB_PUSH_CONTACT` (mailto: or https:). Needs HTTPS. Try it on a real Android phone and on an iPhone (iOS 16.4+, after Add to Home Screen). |
| 👤 | Pitch docs: fill in founder bio and raise amount | Two pitch docs on claude.ai: the AgentLayer pitch and the Memory pitch. |

---

## 1. Tally product

### 1.1 🔜 Verify on real TallyPrime
These have only been tested against `cmd/mocktally`:
- Inventory lines, and Purchase Order / Sales Order import XML (`internal/posting`).
- AlterID range filters (`$AlterID > n`) on Ledger, StockItem and Voucher collections.
- UTF-16 requests (`Client.UTF16`). If Tally rejects them, set `UTF16=false` and compare Tamil ledger names.
- Company counters `ALTMSTID` / `ALTVCHID` in the Company collection. Check that they move on create, edit **and delete**. If a delete doesn't bump `AltVchId`, the periodic reconcile still catches it, as long as `-reconcile-every` is above 0.
- `BILLALLOCATIONS.LIST` inside `ALLLEDGERENTRIES.LIST`: tag names, the `BILLTYPE` text ("New Ref", "Agst Ref", "On Account", "Advance") and the `BILLCREDITPERIOD` format (we parse the digits, e.g. "30 Days").

**Cross-check against:** `tally-export-config.yaml` in [tally-database-loader](https://github.com/dhananjay1405/tally-database-loader) (MIT), which has been used on real TallyPrime. Its field formulas for `trn_voucher`, `trn_accounting`, `trn_inventory` and `trn_bill` are the reference.

### 1.2 🔜 Cheaper bill reading (a ladder, Opus vision last)
Today every bill goes to Opus vision, about $0.03 each. Try the cheapest method first and fall back only when the result fails our existing checks (totals balance, CGST = SGST, the supplier matches a ledger, not a duplicate):
1. **GST e-invoice QR code.** It's a signed JWT (from the government's invoice registration portal) holding both GSTINs, the invoice number and date, the total, the main HSN code and the IRN. Decode it in Go (a QR library plus JWT parsing), and check the signature against NIC's public key. Costs nothing and is exact.
2. **Digital PDFs with a text layer.** Extract the text (pdftotext or a Go PDF library), then fill the fields with rules, or with Haiku as text only.
3. **Photos and scans.** Local OCR with Tesseract (Apache-2.0), then the text goes to Haiku. About $0.0003.
4. **Haiku vision.** `cmd/web -vision-model claude-haiku-5-5` (already a flag). Measure it first on a set of real Indian bills.
5. **Opus vision.** Only for what fails steps 1–4.

Put the ladder in `internal/assistant/bills.go`. Record which step succeeded on each bill (in a Langfuse trace and in `ai_usage`), so the success rate of each step is measured. Expected average: under $0.002 per bill.

### 1.3 📋 GSTR-2B import and matching
B2B purchase invoices that suppliers upload to the GST portal appear in the buyer's GSTR-2B. Import the JSON or Excel file, match it to Tally purchases on GSTIN + invoice number + amount, and flag bills that are missing from Tally, amounts that differ, and tax credit not yet claimed. No AI needed. It also reduces how many bills need photographing at all.

### 1.4 📋 Change history and backdated-edit alerts (accumulated-memory moat)
- Ingest currently overwrites each record. Add an `app.record_versions` table (tenant, guid, alter_id, data, received_at), written in the same transaction as the upsert in `internal/ingest/store.go`.
- Alerts, all SQL: a voucher dated in a closed month or a filed GST period that was edited later; a party's GSTIN or bank details changed; large edits or deletions shortly after a payment.
- Show them as a page plus a WhatsApp alert. History can't be rebuilt later, which is why it's a moat; start collecting it on day one.

### 1.5 📋 Event-triggered agents and a daily WhatsApp CFO brief
- Triggers come from the sync: a party crossing 90 days overdue, a large payment, cash forecast below a threshold, GST due on the 20th.
- Each agent drafts a reminder or payment. It goes into the existing drafts and approvals queue and is never posted without a signature.
- A 9am brief in the user's language. Reuse `books.Desk` and `CashForecast`, the scheduler (`app.schedules`, atomic claims) and `waSend`.

### 1.6 📋 Remembering payment promises
"Will pay on the 15th" in a WhatsApp chat or a note becomes a dated fact on that party (Haiku extraction from short text). Collections follows up when a promise is broken, and `CashForecast` uses promised dates instead of averages. Reuse the bi-temporal facts design from the memory schema (`app.mem_facts`).

### 1.7 📋 Audit copilot for CAs
- SQL checks: duplicate bills, round-figure cash payments, payments to brand-new suppliers, tax credit with no matching purchase, sudden margin drops.
- A multi-client view for one CA, with access set per client. This is the CA sales channel.

### 1.8 📋 Finer permissions — **fix the cache gap first**
The answer cache is keyed by company and question (`cacheKey` in `internal/assistant/assistant.go`). That's safe today because every role sees the same reports. **Before** adding role-limited views (sales staff see receivables but not salaries; branch managers see their branch), add the user's access scope to the cache key, or one user's cached answer could reach someone with less access. Enforce the scopes in SQL as row-level security, not in prompts.

### 1.9 📋 Answers that get cheaper over time
Langfuse traces (§3) record which tier answered each question. Every month, mine the questions that went to the agent tier, cluster them, and turn the frequent ones into free rule templates (`internal/assistant/rules.go`). A cost-per-answer chart is investor proof.

### 1.10 📋 Learned router (RouteLLM idea)
Once Langfuse holds a few thousand real questions, train a router that picks rules, Haiku or Opus per question. [RouteLLM](https://github.com/lm-sys/RouteLLM) (Apache-2.0) reported more than 2× lower cost at the same quality. Its default router uses OpenAI embeddings. Any embedding or small classifier works, since the models are configurable per role (docs/AI-MODELS.md).

### 1.11 🔜 MSME-Bench (evaluation)
**v0 built (7 Dec 2026):** `agentctl bench` runs 40 tasks per model across the three roles, and reports pass rate, cost, time and tokens (docs/BENCHMARK.md). It hasn't been run on all models yet; most of them need an OpenRouter key.

200+ real tasks in English, Hindi and Tamil, each scored by whether it succeeds in 8 of 8 repeated runs (the τ-bench pass^k idea). Run it in CI on prompt or model changes. It gives the pitch a reliability number.

### 1.12 📋 Harden against hidden instructions in bills and messages (CaMeL pattern)
Bills and WhatsApp text are untrusted. Already in place: drafts need a signed approval; ledgers are chosen only from real ledger names; the WhatsApp channel is read-only. Still to do: make sure no tool result from an untrusted source can trigger another tool call or action. See [CaMeL](https://arxiv.org/abs/2503.18813) (code under Apache-2.0).

### 1.13 ⏸ Tamil voice notes on WhatsApp (paused: "not critical for now")
Design is ready; no code is in the repo.
- **Model:** AI4Bharat [indic-conformer-600m-multilingual](https://huggingface.co/ai4bharat/indic-conformer-600m-multilingual) (MIT). Its ONNX path runs on CPU with `transformers` + `torchaudio`, with no NeMo: `model(wav, "ta", "ctc")` on 16 kHz mono audio. The model page now **recommends [Indic-Transcribe](https://huggingface.co/bodhan-ai/indic-transcribe-core)** as better; evaluate that first. The Tamil-only model is `indicconformer_stt_ta_hybrid_ctc_rnnt_large` (NeMo).
- **Gated:** the models need a Hugging Face account that accepts their terms, plus an `HF_TOKEN`. Pin the model revision, because `trust_remote_code` runs code from the repository.
- **Sidecar** (`asr/server.py`): listens on 127.0.0.1 only and requires an `X-ASR-Token` header. ffmpeg converts WhatsApp's ogg/opus to 16 kHz WAV, with a 120 s limit.
- **Go side:**
  - accept `type: "audio"` in the webhook, but only for linked, rate-limited users
  - look up the media id with `GET {WA_API_BASE}/{media-id}`, then download the url with the Bearer token
  - allow only Meta hosts (fbsbx.com, facebook.com, whatsapp.net, fbcdn.net) and cap downloads at 16 MB
  - transcribe, then reply with "🎙 I heard: …" before the answer
  - add the i18n keys `wa.novoice`, `wa.voicefail` and `wa.heard`
- **Settings:** `ASR_URL`, `ASR_TOKEN`, `ASR_LANG` (default `ta`).

### 1.14 📋 Beyond Tally: other ERPs and CRMs
Zoho Books, Busy, Marg, Zoho CRM, HubSpot. Every connector follows the edge pattern: outbound-only, idempotent batches, AlterID-style watermarks. For cloud SaaS, consider:
- [Nango](https://github.com/NangoHQ/nango) for OAuth and syncs
- [Airbyte](https://github.com/airbytehq/airbyte) connectors

**Licence warning:** both main repos use the **Elastic License 2.0**. Self-hosting them internally is fine; offering their features to customers *as a hosted service* is restricted, so get a legal review. Airbyte's individual connectors may be MIT; check per connector.

---

### 1.15 ✅ WhatsApp: the whole app in chat (1 Dec 2026)
- **Built** (`internal/web/wa_bot.go`, `wa_cloud.go`, `wa_notify.go`):
  - menu, summary and 10 reports with Excel attachments
  - drafting entries from text, bill photos and PDFs, bank statements (CSV or XLSX)
  - quotes and quote-to-order, packs and monthly schedules, reminders with statement links
  - audit trail, language and company settings
- **Approvals** happen only in the app, via a secure link (§1.16).
- **Notifications:**
  - owners: "needs approval"
  - the person who drafted it: "posted", "failed" or "rejected"
  - scheduled packs delivered to WhatsApp
- **Language:** Tamil by default until the user writes a real sentence or picks a language. Wording is in `internal/i18n/whatsapp.go`.
- **Links:** `WEB_PUBLIC_URL` sets the address used in approval and statement links. The demo uses `http://127.0.0.1:8080`; the hosted demo should use `https://demo.contextmemory.co`.
- **Tests:** `scripts/tests/run-wa-tests.sh` runs 47 checks through the signed webhook against a mock Graph API, with media uploads and downloads. They cover every flow, role refusals, single-use buttons and notifications. The bill-photo step makes one Claude call.
- **👤 Still yours:**
  1. **Native-speaker review** of the Hindi and Tamil wording.
  2. **Approved WhatsApp template:**
     - Create a UTILITY template with a single body variable `{{1}}`, approved in English, Hindi and Tamil, and set `WA_TEMPLATE_NOTIFY` to its name.
     - Outside the 24-hour window, WhatsApp delivers only templates. Meta's [Template Library](https://developers.facebook.com/documentation/business-messaging/whatsapp/templates/template-library) has ready payment and account-update ones.
     - Templates with a document header accept PDF only, so scheduled Excel packs sent outside the window arrive as a text notice.
  3. **Real-number test:** once the WhatsApp Business number is live, test with real phones (Android and iPhone), including opening approval links.

### 1.16 ✅ Approval devices: several devices per owner (1 Dec 2026)
- **Primary device:** an owner's first device is their primary key, which is the one pinned on the Tally PC.
- **Other devices** (a phone opened from WhatsApp, a second laptop) start out waiting. The primary device signs an **endorsement** for each one.
- **The Tally PC** accepts a device key only with an endorsement from a pinned key of the same owner and tenant, one level deep (`posting.Approvers.Resolve`). So the cloud can carry trust but never create it.
- **Database:** a trigger accepts approvals only from an owner's *active* device.
- **Lost primary:** it's replaced by re-pinning on the Tally PC. There's deliberately no password-or-authenticator reset, because the server checks those, so a compromised server could add its own device.
- **WhatsApp's built-in browser** is detected, and the user is asked to open Chrome or Safari.
- **Tests:**
  - `go test ./internal/posting` (8 ways to cheat)
  - `scripts/tests/devices-e2e.mjs` (API, including a phone approval posted by the real connector)
  - `scripts/tests/ui-devices.mjs` (real Chrome, three browsers)
- **Known limits / next:**
  - **Revocation reaches the server only, not the Tally PC.** A removed device can't get new approval payloads, but its endorsement stays valid on the Tally PC until it expires (1 year). Next step: the connector should accept a revocation list from the cloud. That only ever *removes* trust, so it's safe to take from the server.
  - **Approvals already signed still post.** Removing a device doesn't recall approvals it already signed, because the draft guard forbids rewinding an approval the Tally PC may already be posting.
  - 👤 **Test on a real Android phone and iPhone,** opening approval links from WhatsApp.

### 1.17 ✅ Alerts ("watches"), 2 Dec 2026
- **Ask in chat or on WhatsApp**, in English, Hindi, Tamil or Tanglish, for example:
  - _remind me when I receive payment from Sharma Traders_
  - _alert me if stock of PVC Pipe drops below 50_
  - _alert me if Gupta Electricals overdue crosses 5 lakh_
  - _notify me if bank balance falls below 2 lakh_
  - _remind me when supplier bills are due in 7 days_
- **A separate intent** (`assistant.IsWatchRequest`). "send reminders" and "chase" still mean customer payment reminders.
- **Parsing:** the free rules fill in the alert first; the cheap Claude model (Haiku, structured output) is only a fallback. Party, item and ledger names must match real Tally masters.
- **Confirmation:** every alert is read back and saved only after the user taps **Create alert**.
- **Five kinds** (`internal/books/watches.go`), each a read-only check on synced data, so no approval signature is needed:
  - payment received: an event, counting only receipts that arrive after the alert is set, so edits to old receipts don't trigger it
  - stock below a level
  - overdue above an amount
  - bank or cash balance below an amount
  - supplier bills due within a number of days
- **No spam:**
  - a "once" alert switches off after it fires
  - an "every time" alert fires again only after its condition clears
  - a condition that's already true when you create the alert is reported then, and the alert waits for the next time
- **Checks run after each Tally sync** (`claim_watch_checks()`): each sync is checked once, even with several servers. Delivery is an in-app notification (on the dashboard, with Dismiss) plus WhatsApp, with the template fallback outside the 24-hour window. Alerts are only as fresh as the last sync, and users are told so.
- **Managing alerts:** *alerts* lists them, *stop alert N* stops one, and Settings has a My alerts card. `GET/POST /api/watches` and `POST /api/watches/{id}/stop` cover the same operations. Limit: 20 active alerts per user.
- **Roles:** all roles can create alerts on what they can already read. Revisit this when per-role views arrive (§1.8).
- **Tests:**
  - `go test ./internal/assistant` (detection and parsing in 4 languages)
  - `go test ./internal/books` (rules; every kind against real data with `BOOKS_TEST_DB`)
  - `run-wa-tests.sh` (12 alert checks, including a real receipt firing exactly once)
  - `node scripts/tests/ui-alerts.mjs` (web app)
- **Next:** alerts on GST due dates and sales targets; quiet hours; a daily digest instead of instant alerts.

### 1.18 ✅ Push notifications and the bell (2 Dec 2026)
- **What:** alerts that fire, entries waiting for approval (to owners), and entries posted, failed or rejected (to the drafter) now arrive as phone and laptop notifications, even when the app is closed. The same updates are in a bell in the top bar, with an unread count, the last 50 items, and "Mark all read". Tapping one opens the right screen. On installed apps the icon shows the unread count (Badging API).
- **How:** standard Web Push, with no third-party service or library (`internal/webpush`):
  - Payloads are encrypted to each browser's key (RFC 8291, aes128gcm), so Google, Apple and Mozilla relay them without being able to read them. Checked against the RFC's own test vector.
  - The server signs each request with VAPID (RFC 8292). The key is kept in `WEB_VAPID_KEY_FILE`, mode 600.
- **Safety:**
  - The server only sends to known push services (FCM, Apple, Mozilla, Windows), never to arbitrary URLs.
  - Signing out stops this browser's notifications. A browser that signs in to another account, even in another tenant, leaves the previous account (`push_release`), so a shared PC never gets someone else's alerts.
  - Devices the push service reports as gone (404/410) are deleted. At most 10 devices per user.
  - A notification can only open a screen of this app.
- **Language:** each device gets messages in its own app language.
- **Delivery order:** in-app, then push, then WhatsApp. Entry updates now also reach people who haven't linked WhatsApp.
- **iPhone:** web push works only for an app added to the Home Screen (iOS 16.4+). The app explains this when it's needed.
- **Known limits:**
  - Lock screens show the text, including amounts. A "hide amounts on the lock screen" option is a possible follow-up.
  - There are no quiet hours yet.
- **Tests:**
  - `go test ./internal/webpush` (RFC 8291 vector, VAPID signature, key file, endpoint allowlist)
  - `scripts/tests/run-push-tests.sh` (22 checks: a mock push service, decrypted the way a browser would; covers test, pending, posted and alert pushes, 410 cleanup, account switch and unsubscribe)
  - `node scripts/tests/ui-notifications.mjs` (bell and panel on laptop and phone)

### 1.19 ✅ Drafting reads bank phrasing and typos (2 Dec 2026)
- "HDFC account debited" counts as a payment, and "credited" or "deposited" as a receipt.
- Party names tolerate a one-letter typo: "Kham hardware" finds Khan Hardware.
- When the AI isn't sure, it shows its best guess with a "please check" warning instead of nothing.
- When reading fails, the message says what was missing: the amount, the direction (paid or received) or the party.
- Tests: `go test ./internal/assistant -run Draft`.

### 1.20 ✅ Drafting never guesses a party; the preview is editable (2 Dec 2026)
- Found in testing: "Paid Khan Enterprises 12000 for Steel from HDFC" was drafted to **Bharat Steel Supplies**, because the rules matched one shared word ("Steel", the item bought).
- Rules now accept a party only if every distinctive word of its ledger name is in the note, with a one-letter typo allowed (`books.MatchLedgerAll`).
- The AI may now answer "not in the ledger list" and can't be pushed into a substitute. The preview then says *"Khan Enterprises" isn't a ledger in Tally… Did you mean Khan Hardware?*, in English, Hindi or Tamil.
- **Ledger suggestions while typing.** Matching Tally ledgers appear as chips, matched from the start of the name (or a two-word phrase). Nothing is suggested for the amount or after "for".
- **Editable preview.** Type, date, amount, party and bank can be changed. Each change is re-checked live through `POST /api/drafts/check`, and submit is disabled while there's an error. The server re-validates on submit and re-derives the party from the entries. The audit trail records `edited: true`.
- Also fixed:
  - `/api/ledgers` returned `Name`/`Group`, so the bank reco, quotes and report ledger pickers were empty.
  - Long ledger names, and the quote form, made phone pages scroll sideways.
  - The install-bar icon had no size, so it filled the page.
- Tests: `go test ./internal/assistant ./internal/books`, `scripts/tests/ui-drafting.mjs` (24 checks), and `ui-layouts.mjs`, which now covers every screen, the report ledger tab and oversized icons.
- Demo videos: `scripts/demo-videos.sh [out-dir] [devices] [langs]` records the dark-mode feature walk-through per form factor and language (`scripts/demo-video.mjs`).

### 1.21 ✅ Ask redesigned for owners; voice; problems found before they're asked about (3 Dec 2026)
Plan and research: `docs/DEMO-ASK-PLAN.md`. Voice and DigitalOcean hosting: `docs/VOICE.md`.

**Ask**
- **Opens on "Today".** Briefing cards come from `GET /api/briefing`, with no AI cost. They cover:
  - bounced cheques and possible duplicate payments
  - the 13-week cash low point and who to call first
  - expense spikes and supplier price rises
  - supplier bills over 45 days (MSME, s.43B(h)) and cash payments over ₹10,000 (s.40A(3))
  - dead stock, and entries waiting for the owner's approval

  Starter questions are grouped by worry (money in, money out, can I afford it, profit, stock & tax).
- **Answers are cards.** Each has:
  - a headline with the figure, a status colour, and at most 3 points
  - an optional chart, and a table whose rows open the ledger's entries
  - "Explain more", actions, Share (WhatsApp or the system share sheet), and follow-up chips

  The AI writes in this shape by prompt, and `parseAgentAnswer` enforces it: an overlong headline or extra points move to Details. Rule answers are split the same way (`cardify`). Cost, tokens and latency moved inside "Where these numbers come from".
- **New instant questions.** These are rules over the books (`internal/books/insights.go`), answered before the AI tier:
  - what needs my attention, who should I call
  - did I pay anyone twice, is any supplier charging more, who is paying slower
  - MSME 45-day bills, cash over ₹10,000, dead stock, can I pay salaries and GST
- **Per-party dues.** "How much does X owe?" gives X's open bills.
- **Spoken party names.** Names in Tamil or Devanagari script ("சர்மா Traders", "शर्मा ट्रेडर्स") are matched to ledgers by `books.MatchLedgerSpoken`: transliteration plus a consonant skeleton.

**Voice**
- A mic button in Ask and in Draft an entry. The text lands in the box to be checked; nothing is sent from speech.
- Self-hosted speech (`WEB_STT_URL`, OpenAI-compatible, e.g. Speaches + faster-whisper) is sent the ledger names as a hint. Otherwise the browser's own recognition is used (`WEB_VOICE_BROWSER=0` turns it off).
- `POST /api/voice/transcribe` sniffs the audio type, caps the size and rate-limits. Audio isn't stored.

**Bank reco**
- Statement lines not in Tally are classified, so they aren't drafted blindly:
  - a bounced cheque pair (nothing to post) or a reversal (if the receipt is in Tally)
  - a possible duplicate payment (with a refund-request message)
  - bank charges, and money from an unknown sender

**Bills**
- An overcharge names the amount ("₹2,000 more, ₹2,360 with GST; ask for a credit note").
- A bill already waiting for approval, or twice in one upload, is refused.
- The purchase head ("Booked to") can be changed before submitting.

**Demo data and samples**
- The seed plants stories relative to today: Iyer & Sons slowing and bouncing a cheque, a duplicate Ganesh payment, Lakshmi's 8% price rise, electricity up after a new furnace, cash payments over ₹10,000, an Om Logistics freight bill 52 days unpaid, and Gupta Electricals as the dominant customer.
- Suppliers are paid oldest bill first.
- New ledgers: Freight Inward, Bank Charges, Repairs & Maintenance, Suspense A/c. The mock Tally knows Tally's built-in groups.
- `scripts/make-samples.mjs` makes fictitious supplier bills (PDF, phone photos, a WhatsApp forward, a handwritten cash memo, a Tamil bill) and a bank statement built from the demo's own HDFC ledger, with stories planted.

**Tests:** Go tests for insights, card parsing, spoken-name matching, bank-line classification and voice; `scripts/tests/ui-ask.mjs` (33 checks, no AI); `scripts/tests/ui-voice.mjs` (Chrome's fake microphone, full path).

### 1.22 ✅ Any AI provider, chosen per role (7 Dec 2026)
- All AI calls go through `internal/llm`. Each role (classifier, analysis, vision) picks its own provider and model in `AI_CONFIG`, a JSON file or inline JSON. Nothing else in the code depends on a vendor.
- Providers: Anthropic's own API (keeps prompt caching, effort and refusal fallbacks), and any OpenAI-compatible server. OpenAI, OpenRouter, Gemini, DeepSeek and Ollama are built in; vLLM, Groq and private gateways can be declared with a `base_url`.
- Each model needs a price, so budgets and cost reports stay accurate. Keys come only from environment variables or key files. A missing key means rules-only mode; a configuration mistake stops the server from starting.
- Tested live: Opus, Haiku through the OpenAI protocol (tool loop), and a local Qwen3-VL through Ollama (sorting, alerts, reading a bill photo). See docs/AI-MODELS.md.
- **Next:** shrink photos before sending them, which cut one bill from 5,968 to 1,241 tokens. Let a vision provider declare that it can't take PDFs (Ollama, vLLM), so the app can say so or turn the PDF into an image.


### 1.23 ✅ Malayalam and Arabic (8 Dec 2026)
- **What:** the app, the free rules tier, the morning briefing, alerts, reminders, the CFO desk, push notifications and the AI's replies now work in Malayalam and Arabic as well as English, Hindi and Tamil. Arabic turns the whole layout right to left; charts and amounts stay left to right.
- **Where:** `i18n.Langs` is the one list of languages (`internal/i18n`). Server sentences are `[en, hi, ta, ml, ar]` (`say(...)`, `i18n.more`); the interface is `static/i18n-ml-ar.js`. Self-hosted Noto Sans Malayalam and Arabic fonts (OFL).
- **Free answers:** Malayalam and Arabic keywords for the rules tier and the insight finders, so the suggested questions cost nothing (`TestMalayalamArabic`).
- **Database:** every language CHECK widened to the five languages (end of `schema.sql`).
- **Also fixed:** the day's highlights now stay at the top of Ask (a folded "Today" bar once a conversation starts). Signing out and switching company now clear the conversation, so the next person on the browser doesn't see it.
- **Not done:** the WhatsApp bot's menus and buttons (`waCat`) are still English for Malayalam and Arabic users; their answers are in their language. WhatsApp templates must also be approved in `ml` and `ar` before sending outside the 24-hour window.
- **Before customers:** native-speaker review of all Malayalam and Arabic text (machine-drafted). Decide whether Gulf customers need AED and VAT rather than ₹ and GST: this release translates the interface only.
- **Demo video:** `scripts/demo-video-mobile.sh` records the phone walk-through in English, switches to Arabic on camera, opens the bill and the bank statement before uploading them, and adds an English voice-over.


### 1.24 ✅ UAE companies: dirhams and VAT (8 Dec 2026)
- **What:** a company's country in Tally (the connector now reads `COUNTRYNAME`) sets its region. For a UAE company the app shows dirhams with Western grouping (AED 1,234,567, chart ticks in K/M), says VAT and TRN instead of GST and GSTIN, and drops the Indian rules (MSME 45 days, the ₹10,000 cash limit).
- **Tax logic, not just words:** the VAT summary reads the VAT ledgers and dates each quarter's return to the 28th after it; the cash forecast pays VAT quarterly on that day; the month-end checklist checks last quarter's VAT; the bill reader takes UAE VAT invoices (one 5% line, TRN checked as 15 digits); quotes offer 5% or 0%.
- **How:** `app.companies.region` (IN/AE) from the ingest batch; `books.Region`. Reports still compute in the books' own numbers and say "₹"/"GST"; for a UAE company every JSON response passes through `Region.Localize` (`internal/web/region.go`), and the app's `inr()`/`tick()`/`tr()` format by region. The AI gets the company's currency and tax in its prompt.
- **Demo:** a second company, Bayan Trading LLC (Dubai), generated by `agentctl seed -profile uae` with the same planted stories in AED; samples in `demo/samples/uae` (`scripts/make-samples-uae.mjs`). The India demo books are unchanged (fingerprint test in `internal/seed`).
- **Verify on real TallyPrime:** the `COUNTRYNAME` company field, and a UAE-edition Tally's VAT ledger names.
- **Not done:** financial year is still April to March for every company (UAE companies often use January to December); WhatsApp and the Excel packs still show rupee formatting for UAE companies; UAE corporate tax (9%) isn't modelled.

---


## 2. Organisation memory (a separate product; pitch doc exists)

✅ **Done:** schema v0.4 in `internal/db/schema.sql`: `app.mem_*` tables under forced row-level security.

📋 **To build**, in order:
1. `internal/memory`:
   - ingest documents with their access lists
   - map structured records with code (no AI)
   - triage text and extract with Haiku
   - bi-temporal supersession (`valid_from` / `valid_to` / `superseded_by`)
2. `internal/connectors`: Slack, Gmail, Google Drive, HubSpot, Jira, file upload (token first, then OAuth).
3. **Access-aware search.** A fact is visible only if the user can see at least one of its source documents (`source_doc_ids` against `mem_docs.acl`), enforced in SQL.
4. `POST /v1/context/search` and MCP memory tools; memory tools inside the Tally assistant.
5. Agents with schedule and event triggers; actions go to `mem_actions`, which needs approval.
6. Meeting transcript ingestion.
7. UI pages: Memory, Connections, Agents, Actions, Meetings, with Tamil and Hindi strings.
8. End-to-end tests against mock providers.

**Design references** (borrow the ideas, keep Postgres):
- [Graphiti](https://github.com/getzep/graphiti) (Apache-2.0): bi-temporal knowledge graph
- [Mem0](https://github.com/mem0ai/mem0) (Apache-2.0): cheap fact consolidation
- [HippoRAG](https://github.com/OSU-NLP-Group/HippoRAG) (MIT): graph-based retrieval
- [LLMLingua](https://github.com/microsoft/LLMLingua) (MIT): compress long documents before Claude. Not worth it for Tally's short prompts, but useful here.
- Onyx: its permission sync is enterprise-licensed. Don't copy it; build our own access lists.

---

## 3. Platform

| | Item | Notes |
|---|---|---|
| ✅ | UI redesign (1 Dec 2026) | Dark navigation rail, indigo accent (#4f46e5), self-hosted Inter + Noto Sans Tamil/Devanagari (OFL, `static/fonts`), icon nav in three groups, split login, Ask welcome screen. Chart colours validated for colour-blind safety in both themes (sales #4f46e5 / purchases #0d9488; dark #7b7cf2 / #0fa391; ageing uses a single-hue indigo ramp, oldest strongest). Strict CSP stays: **no inline `style` attributes**, use classes. |
| 👤 | Native-speaker review of the new UI strings | Login and Ask welcome strings added to `static/i18n.js`. |
| ✅ | Layouts for every device, app-like feel (2 Dec 2026) | **Phones (≤640px):** bottom tab bar (Home, Ask, Entries, Reports, More), compact translucent header, Ask as a chat with the question box fixed above the tab bar, 2-column KPIs, sideways-scrolling tabs, bottom-sheet dialogs that swipe down to close. **Tablets/iPads (641–1180px):** slim icon sidebar with 2-line labels, 2 or 4 KPIs across. **Laptops (>1180px):** unchanged. **Behaviour:** installable from the browser (shortcuts to Ask, Entries and Reports); respects the notch and home bar; no tap flashes or zoom-on-focus; buttons press visibly; loading placeholders; screens fade in; data refreshes when you return to the app; `/` opens Ask and Esc closes dialogs on laptops; animations are off for users who prefer reduced motion. **Fixes:** tertiary text raised to WCAG AA; answer labels translated; page columns use `minmax(0,1fr)` so wide tables never widen the page. Test: `node scripts/tests/ui-layouts.mjs <dir>`. 👤 Try "Add to Home Screen" on a real iPhone and Android. |
| ✅ | Langfuse tracing (`internal/telemetry`) | OTLP/HTTP JSON to `/api/public/otel/v1/traces` with header `x-langfuse-ingestion-version: 4`. The older `/api/public/ingestion` batch API is no longer the documented path. No content by default. |
| 🔜 | Test against a real self-hosted Langfuse | Langfuse's docker compose; check traces, costs and tier tags appear; build a "cost per answer by month" dashboard. Only tested against a capture server so far. |
| 📋 | Cloud deployment | Follow the deployment prompt prepared earlier: managed Postgres, TLS, secrets in a secret manager, connector installer for Windows. |
| 📋 | Ageing by due date | Bill-wise ageing currently ages from the bill date; `OpenBill.Due` (credit period) is stored but not yet used for "overdue by" views. |

---

## 4. Research already done (don't repeat it)

**Licences checked** (Dec 2026):

| Project | Licence | Commercial use |
|---|---|---|
| tally-database-loader | MIT | ✅ (credited in THIRD_PARTY_NOTICES.md) |
| Langfuse | MIT core; `/ee` proprietary | ✅ core only |
| AI4Bharat IndicConformer | MIT (models gated on Hugging Face) | ✅ |
| RouteLLM, Graphiti, Mem0, CaMeL | Apache-2.0 | ✅ |
| LLMLingua, HippoRAG | MIT | ✅ |
| Nango, Airbyte | Elastic License 2.0 | ⚠️ not as a hosted service without legal review |
| Tesseract OCR | Apache-2.0 | ✅ |

**Papers and benchmarks referenced:**
- Benchmarks: CRMArena / CRMArena-Pro, τ-bench (pass^k), TheAgentCompany, Spider 2.0
- Knowledge graphs and memory: the Sequeda knowledge-graph accuracy study, Zep/Graphiti, HippoRAG, Mem0
- Safety: CaMeL
- Indian-language evaluation: MILU
- Cost: RouteLLM, FrugalGPT, LLMLingua

**Decisions already made:**
- The AI is configurable per role (`AI_CONFIG`, docs/AI-MODELS.md). The default is Claude: Opus 5.5 for analysis and bills, Haiku 5.5 for classification and extraction.
- Cost display is optional and **off by default**.
- Language: replies follow the user's language (Tanglish → Tamil script; Hinglish → Devanagari). Tamil-first launch.
- Rules and SQL before AI; every write needs a signed maker-checker approval; tenant isolation through forced row-level security.
- No reverse engineering of competitors (Riko's EULA forbids it); use their public docs.

## 5. How to test

| What | Command |
|---|---|
| Unit tests | `go test ./...` |
| Ageing ties to ledgers | `BOOKS_TEST_DB=postgres://…/agentlayer_e2e go test ./internal/books` after `scripts/e2e.sh` |
| Sync, security, tenant isolation | `scripts/e2e.sh` |
| Web API + feature parity (61 checks, each on a fresh demo; parity spends a few cents on one Claude bill read) | `scripts/tests/run-web-tests.sh` |
| WhatsApp, every flow incl. alerts (59 checks; one Claude bill read) | `scripts/tests/run-wa-tests.sh` |
| Alerts in the web app (fresh demo) | `node scripts/tests/ui-alerts.mjs` |
| Push notifications (22 checks; mock push service, decrypts like a browser; no AI) | `scripts/tests/run-push-tests.sh` |
| Bell and notifications panel, laptop and phone (fresh demo) | `node scripts/tests/ui-notifications.mjs` |
| Approval devices: API (15) and real Chrome (10), on a fresh demo | `node scripts/tests/devices-e2e.mjs`, `node scripts/tests/ui-devices.mjs` |
