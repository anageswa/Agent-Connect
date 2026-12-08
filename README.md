# AgentLayer Tally connector (v0.1)

Syncs TallyPrime books to a multi-tenant cloud store, built security- and scale-first.

```
Windows PC (customer)                          Cloud (this Mac in dev)
┌──────────────────────┐                       ┌───────────────────────────────┐
│ TallyPrime :9000     │◄─ loopback only ──┐   │ ingest  (mTLS 1.3, stateless) │
│ connector.exe        │───────────────────┴──►│   └─ Postgres, RLS forced     │
│  (read-only, outbound│  device certificate   │      per tenant, partitioned  │
│   only, no secrets   │  + idempotent batches │      append-only audit log    │
│   except its cert)   │                       └───────────────────────────────┘
└──────────────────────┘
```

## What is implemented

| Concern | How |
|---|---|
| Tally's port has no auth | connector refuses non-loopback Tally URLs unless `-allow-remote-tally` |
| Device identity | mTLS client cert (90-day, ECDSA P-256); server pins its SHA-256 in `app.devices`; `agentctl device revoke` is instant |
| Tenant isolation | Postgres RLS **enabled and forced** on every tenant table; tenant comes from the cert lookup, never the request body; apps use non-superuser, NOBYPASSRLS roles; ingest refuses to start as a superuser |
| Least privilege | `ingest_app` can't read the device registry or alter the audit log; `query_app` (for the AI layer) is read-only |
| Retries / double-apply | content-derived idempotency keys; server records every key in `app.ingest_batches` |
| Out-of-order data | upsert only replaces a row with a higher AlterID |
| Deletions | periodic GUID reconciliation tombstones (never hard-deletes) missing objects; a circuit breaker refuses deleting >20% at once |
| Not freezing Tally | cheap GUID+AlterID index pass, then fetch in windows (default 500), throttled |
| Thundering herd | random jitter per cycle, exponential backoff with full jitter on errors |
| Hostile payloads | 16 MB compressed / 128 MB decompressed caps (zip-bomb safe), strict JSON, contract validation, per-device rate limit |
| Tally quirks | UTF-16 responses and illegal control characters handled |
| Scale headroom | stateless ingest (add replicas), `app.records` hash-partitioned by tenant |

Not yet: write-back to Tally (will need signed approvals verified on the device), signed auto-update, Windows service install, key storage in the Windows certificate store, managed CA, multi-replica rate limiting.

## Try it

```bash
go test -race ./...          # unit + sync tests against the mock Tally
./scripts/e2e.sh             # full stack: mock Tally -> connector -> mTLS -> ingest -> Postgres RLS
./scripts/dev-up.sh          # persistent dev env + dist/windows-bundle.zip for the Tally laptop
```

## Real Tally on the Windows laptop

1. Install **TallyPrime** from tallysolutions.com and choose **Work in Educational Mode**.
2. Create a company (e.g. `Agent Demo Pvt Ltd`, books from 1-Apr-2026).
3. Enable the server: **F1 (Help) → Settings → Advanced Configuration → Enable HTTP/XML server, port 9000**.
4. Copy `dist/windows-bundle.zip` to the laptop and unzip.
5. In PowerShell inside the folder:
   ```powershell
   .\seed-tally.ps1 "Agent Demo Pvt Ltd"     # loads sample ledgers + vouchers via Tally's XML import
   .\run-connector.ps1 -once                 # one sync to the Mac; drop -once to keep syncing
   ```
6. On the Mac: `source .dev-env/env && bin/agentctl stats -tenant $(cat .dev-env/tenant_id)`

Both machines must be on the same network; allow incoming connections for `ingest` if macOS asks.

### Verify on real Tally (the mock can't prove these)
- The inline-TDL collection export and the `$AlterID` filter formula (not in Tally's public XML page).
- Field names in voucher exports (`ALLLEDGERENTRIES.LIST`), and the exact error texts.
- Educational Mode's date rule and whether it limits XML import.

## End-to-end demo (web app)

```bash
ANTHROPIC_API_KEY=sk-ant-...  ./scripts/demo.sh     # key optional; SHOW_COST=1 to show AI cost on answers
# Other AI providers (OpenAI, OpenRouter, Gemini, a local Ollama...) per role: AI_CONFIG, see docs/AI-MODELS.md
open http://127.0.0.1:8080                          # rahul@acme.test / demo-owner-pass · priya@acme.test / demo-accountant-pass
```

What it shows: dashboard (KPIs, monthly chart, ageing), chat with your books in English/Hinglish, reports + CSV,
WhatsApp reminders (click-to-chat), drafted entries → owner signs in the browser (WebCrypto, non-extractable key) →
connector verifies the signature against keys pinned on the Tally PC → posts to Tally → syncs back, and an audit trail.

### AI cost strategy (cheapest correct path wins)
| Tier | What answers | Cost |
|---|---|---|
| 0 cache | same question, same data version (`app.answer_cache`) | $0 |
| 1 rules | keyword + Hinglish intent router → SQL report → template | $0 |
| 2 classifier | A small model (default Claude Haiku 5.5) maps unusual phrasing to a known report (structured output) | ~$0.0001 |
| 3 agent | A strong model (default Claude Opus 5.5) at low effort, read-only tools, cached system prompt + tools, compact tool results, ≤6 steps | cents |

Plus: per-tenant monthly budget (agent pauses, rules keep working), usage recorded per call, entry drafting by rules first
and Haiku (with ledger names as an enum) only when rules can't tell. Cost display is **off** for customers; turn on per tenant
(`agentctl settings set -show-ai-cost`) or for demos (`web -show-cost`). Prices in `internal/assistant/claude.go` are estimates.

## Feature parity (v0.3)
| Area | What's built | Notes |
|---|---|---|
| Reports | P&L, balance sheet, trial balance, cash flow, receivables/payables ageing, GST summary, stock & dead stock, Sales/Purchase/Receipt/Payment registers, day book, ledger statements, expenses, monthly trend; CSV export | All SQL over synced data; TB and BS balance |
| CFO desk | 13-week cash forecast, what-ifs (late payer, new cost, big order, early-pay discount, stress), working capital (DSO/DPO/DIO), health check, top-3 actions | Deterministic; "Ask AI to explain" |
| Bills → Tally | Photo/PDF → vision model (default Claude) → Purchase voucher with input GST | Arithmetic, GST slab, GSTIN and duplicate checks; files never stored |
| Bank reconciliation | CSV statement parsed in the browser; ±4-day amount matching; missing lines → drafts | PDF/XLSX statements: next |
| Quotations → sales orders | Quote, print/PDF, convert to Sales Order draft → owner signs → Tally | Sales orders excluded from sales |
| Packs | MIS (Excel), dunning, month-end close checklist; monthly/weekly schedules | Scheduler is replica-safe |
| Reminders | WhatsApp click-to-chat, email (mailto), shareable statement link (signed, 7-day, revocable) | EN / हिन्दी / தமிழ் |
| Security | TOTP two-step login (AES-GCM secrets, replay-safe), maker-checker + device signatures, RLS everywhere | |
| MCP connector | `POST /mcp`, 17 read-only tools, per-user/company expiring tokens, Origin check | `claude mcp add --transport http agentlayer http://127.0.0.1:8080/mcp --header "Authorization: Bearer al_pat_…"` |
| WhatsApp chat | Meta Cloud API webhooks (signed, de-duplicated), number linking by one-time code, Q&A in any of the 3 languages | Needs a WhatsApp Business account: set `WA_*` env vars |
| Mobile | Installable PWA (manifest + app-shell service worker; financial data never cached) | Native apps: not built |

Verify on real Tally: Purchase vouchers with `REFERENCE`, Sales Order XML with item lines, and inventory lines in accounting view.

## AI tracing with Langfuse (optional)

Run a self-hosted Langfuse (MIT core) and set these on `cmd/web`:

| Variable | Meaning |
|---|---|
| `LANGFUSE_HOST` | e.g. `http://langfuse.internal:3000` |
| `LANGFUSE_PUBLIC_KEY` / `LANGFUSE_SECRET_KEY` | project API keys |
| `LANGFUSE_CAPTURE_CONTENT` | `1` to include question text. **Off by default**: only model, tokens, cost, latency, tier and opaque ids are sent |

Each question becomes one trace tagged with the tier that answered (cache, rules, classifier, agent), with every AI call as a child generation. Export is asynchronous and best-effort: Langfuse being slow or down never affects answers.

## Tally sync improvements (from tally-database-loader, MIT)

- Requests go to Tally as UTF-16, which handles Tamil and ₹ names most reliably.
- Each cycle first reads Tally's company change counters; unchanged masters or vouchers are skipped without an export.
- Vouchers carry their bill references, so receivables and payables ageing is **bill-wise** (New Ref / Agst Ref / On Account), falling back to oldest-first only where Tally has no references. Ageing always ties to the ledger balance (`go test ./internal/books` with `BOOKS_TEST_DB` set).

See `THIRD_PARTY_NOTICES.md`.

## Roadmap

Open work, implementation notes and past research: [docs/ROADMAP.md](docs/ROADMAP.md).
