# Choosing the AI models

The app gives AI three jobs. Each job, called a role, can use a different
provider and model.

| Role | What it does | How often | Default |
|---|---|---|---|
| `classifier` | Matches unusually worded questions to a standard report, and parses alerts and typed entries ("paid Sharma 20k by HDFC") | Only when the free rules can't tell | Claude Haiku 5.5 |
| `analysis` | Answers open-ended questions using the read-only report tools | Only for questions the rules can't answer | Claude Opus 5.5 |
| `vision` | Reads purchase bills from photos and PDFs | Once per uploaded bill | Claude Opus 5.5 |

Most questions never reach a model: rules answer them for free, and a
repeated question on unchanged data comes from the cache.

All AI calls go through `internal/llm`. Nothing else in the code depends on a
particular vendor.

## Providers

| Provider | Type | Key | Notes |
|---|---|---|---|
| `anthropic` | Claude's own API | `ANTHROPIC_API_KEY` | Prompt caching, effort control, and an automatic retry on a fallback model if Claude declines |
| `openai` | OpenAI-compatible | `OPENAI_API_KEY` | |
| `openrouter` | OpenAI-compatible | `OPENROUTER_API_KEY` | Hundreds of models through one key. OpenRouter charges the provider's price plus a 5.5% fee on credits. |
| `gemini` | OpenAI-compatible | `GEMINI_API_KEY` | Google's OpenAI-compatible endpoint |
| `deepseek` | OpenAI-compatible | `DEEPSEEK_API_KEY` | |
| `ollama` | OpenAI-compatible | none | A local server at `127.0.0.1:11434` |

You can declare any other OpenAI-compatible server, such as vLLM, Groq,
Together or a private gateway, under `providers` with its `base_url`.

## Configuration

Set `AI_CONFIG` to a JSON file path, or to the JSON itself. Roles you leave out
keep the defaults. API keys never go in this file. Each provider names the
environment variable or file that holds its key, with `key_env` or `key_file`.

```json
{
  "providers": {
    "private-vllm": {"type": "openai", "base_url": "http://10.0.0.7:8000/v1"},
    "openrouter":   {"key_file": "~/.agentlayer/openrouter_key"}
  },
  "classifier": {"provider": "openrouter", "model": "google/gemini-2.5-flash",
                 "price": {"in": 0.30, "out": 2.50, "cache_read": 0.075}},
  "analysis":   {"provider": "anthropic", "model": "claude-sonnet-5-5"},
  "vision":     {"provider": "private-vllm", "model": "Qwen/Qwen2.5-VL-7B-Instruct",
                 "price": {"in": 0, "out": 0}}
}
```

- **Prices.** Claude models have built-in prices. Every other model needs a
  `price`, in US$ per million tokens, so that the monthly AI budget per
  customer and the cost reports stay accurate. Use 0 for a self-hosted model.
  The server won't start if a price is missing.
- **Errors.** The server also refuses to start on an unknown provider, a
  missing `base_url`, or a misspelt key.
- **Missing keys.** If a role's API key is missing, the server starts in
  rules-only mode and logs which key is missing.
- **Command-line flags.** `-analysis-model`, `-classifier-model` and
  `-vision-model` still change the default Claude models when `AI_CONFIG`
  doesn't set those roles.
- **Startup log.** The log shows the model each role uses, for example:
  `"AI enabled" classifier=ollama:qwen3-vl:4b-instruct analysis=anthropic:claude-opus-5-5 …`

## What a model needs to handle each role

| Role | Must support |
|---|---|
| `classifier` | Structured JSON output (`response_format` with `json_schema`). Replies wrapped in a code fence are also accepted. |
| `analysis` | Tool (function) calling, over several steps. The app checks every figure in the answer against the tool results, and marks the answer "verified" only when they all match. |
| `vision` | Image input. PDF bills also need PDF input as an OpenAI `file` part. OpenAI, OpenRouter, Gemini and Anthropic accept PDFs; Ollama and vLLM don't, so those deployments can only read photos. |

## Tested on 7 Dec 2026

We ran each role against the running demo. The unit tests in
`internal/llm/llm_test.go` also pass. They check the configuration rules, and
run the tool loop, structured output, attachments, retries and refusals
against a fake OpenAI-compatible server.

| Setup | Analysis question | Unusually worded question | Alert | Bill photo |
|---|---|---|---|---|
| Default (all Claude) | Opus: 3 calls, $0.048 | Haiku: $0.0001 | Haiku: correct | Opus: 5,968 tokens, $0.029 |
| Mixed | Haiku through the OpenAI-compatible protocol: 2 calls, $0.0016 | Local Qwen3-VL 4B: free | Local Qwen: parsed, but set "once" instead of "every time" | Local Qwen, photo shrunk to 900 px: 1,241 tokens, free, every figure correct |

What we learned:
- **Small local models make more mistakes on wording.** Check a model on
  real questions before you use it for a role.
- **Ollama's default context of 4,096 tokens is too small for a full-size
  phone photo.** Start Ollama with `OLLAMA_CONTEXT_LENGTH=16384`.
- **Shrinking photos cuts cost a lot.** The same bill took 5,968 tokens at
  full size and 1,241 at 900 px. It isn't automatic yet.
