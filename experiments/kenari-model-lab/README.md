# Kenari Model Lab v1

An isolated, opt-in experiment for evaluating models exposed through Kenari's OpenAI-compatible API. This is not a NAEOS runtime integration and does not grant models execution authority.

## Safety boundary

- No API key is committed. Set `KENARI_API_KEY` in the process environment.
- Network access occurs only when a command is explicitly run.
- Use synthetic or approved, non-sensitive benchmark inputs. Do not submit private repository contents, credentials, personal data, or production evidence.
- The model ID must be explicitly selected. The lab does not silently choose a model or route tasks.
- Responses are proposals only. No tools, shell, repository writes, migrations, or external side effects are available to the model.
- Costs and provider-side retention are not assumed to be zero. Confirm Kenari grant terms and model pricing before live calls.

## Requirements

Python 3.11+, standard library only.

## Setup

```bash
export KENARI_API_KEY="..."
export KENARI_BASE_URL="https://kenari.id/v1"
export KENARI_ALLOWED_MODELS="MODEL_ID_1,MODEL_ID_2"
```

On Windows PowerShell:

```powershell
$env:KENARI_API_KEY = "..."
$env:KENARI_BASE_URL = "https://kenari.id/v1"
$env:KENARI_ALLOWED_MODELS = "MODEL_ID_1,MODEL_ID_2"
```

## Commands

List models available to the key:

```bash
python experiments/kenari-model-lab/__main__.py models
```

Run a benchmark only after reviewing the case file and selecting an explicit model:

```bash
python experiments/kenari-model-lab/__main__.py benchmark \
  --model MODEL_ID \
  --cases experiments/kenari-model-lab/cases.example.jsonl \
  --out results.jsonl
```

The example case is synthetic. Results include model ID, case ID, UTC timestamp, latency, token usage when supplied by the API, response text, and status. Treat output files as potentially sensitive.

## Configuration

- `KENARI_BASE_URL`: defaults to `https://kenari.id/v1`.
- `KENARI_API_KEY`: required for network commands.
- `KENARI_TIMEOUT_SECONDS`: defaults to 45; valid range 1–180.
- `KENARI_ALLOWED_MODELS`: required operator-maintained comma-separated allowlist. `complete()` rejects any model ID not present in this allowlist before making a provider request. An empty or unset allowlist denies all inference calls by default. Populate it only with model IDs explicitly reviewed and approved for the experiment; catalog discovery alone does not grant approval.

The adapter calls `GET /models` and `POST /chat/completions`. It does not assume all catalog models support the same capabilities.

## Evaluation protocol

Compare models using identical cases, prompts, temperature, and output limits. Score results independently for correctness, completeness, instruction adherence, security reasoning, and reproducibility. Record failures; do not select a winner from one sample.

## Scope and non-goals

This module is an experiment harness only. It does not modify NAEOS core, policy, authorization, runtime, evidence store, or production configuration. Promotion requires a separate design review, security review, tests, and an approved pull request.
