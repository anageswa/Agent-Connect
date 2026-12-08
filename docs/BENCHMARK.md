# MSME-Bench: testing AI models on AgentLayer's real work

`agentctl bench` runs the same tasks through any list of models and scores
them. Use it before moving any role to a cheaper model.

## What it tests

| Role | Cases | Passes when |
|---|---|---|
| `classifier` | 15 oddly worded questions (English, Hinglish, Hindi, Tamil, Tanglish) | The right report, the reply language, and the party when one is named |
| `classifier` | 6 alert requests | The right kind, party, item or ledger, amount, and "once" or "every time" |
| `classifier` | 6 typed entries ("paid Sharma 20k by HDFC") | The right type, party, amount and bank. For a shop that isn't in Tally, it must say so rather than guess |
| `analysis` | 7 open questions | The answer has the right figure (within 1%) or name, worked out from the books at run time, in the language asked |
| `vision` | 6 sample bills (`demo/samples`) | The right supplier, invoice number and total; the overcharge on bill 02 is caught; the unknown shop on bill 06 stays unmatched |

The cases are in `internal/bench/cases.go`. Each task calls the model directly
and skips the free rules, so the model is scored on exactly the work it would
get in production.

## Running it

1. Start the demo (`./scripts/demo.sh`). The benchmark reads its database
   inside transactions that are always rolled back, so it changes nothing.
2. List models in `bench/models.json`. Providers are written the same way as
   in `AI_CONFIG` (docs/AI-MODELS.md). Give a price for each non-Claude model.
3. Run it:

```sh
ADMIN_DATABASE_URL="postgres://$(whoami)@localhost:5432/agentlayer_demo?sslmode=disable" \
  bin/agentctl bench -models bench/models.json -runs 1 -json results.json
```

- Use `-roles analysis,vision` to test only some roles.
- Use `-runs 8` for a reliability score: a task counts only if it passes all
  8 runs.
- Models whose API key is missing are skipped, and the run says so.
- The output is a table with tasks passed, cost per task and per 1,000 tasks,
  median time, average tokens, and for analysis, how often every figure
  matched a tool result.

**It spends real money.** Running every role once on Opus, Sonnet and Haiku
costs about $0.70. The 16 OpenRouter models together cost a few dollars,
more for models that think before answering.

## Public benchmarks that cover parts of this

| Benchmark | Covers |
|---|---|
| BFCL (Berkeley Function-Calling Leaderboard), τ²-bench | Tool calling and multi-step tool use |
| FinQA, TAT-QA, ConvFinQA, FinanceBench | Number questions over financial tables and filings |
| SROIE, CORD, DocVQA, OCRBench | Reading receipts and documents |
| MILU, IndicGenBench | Indian languages |

None of them covers Tally books, code-mixed Hindi or Tamil questions, or
Indian GST bills, so use them only to shortlist models.

## Next

Grow this to 200 or more tasks taken from real customer questions, once
pilots are live (roadmap 1.11).
