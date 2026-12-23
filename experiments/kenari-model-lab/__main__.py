# Copyright 2025 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0

"""Minimal OpenAI-compatible Kenari API experiment client (stdlib only)."""
from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
from urllib.parse import urlsplit
from datetime import datetime, timezone
from pathlib import Path
from typing import Any


class KenariError(RuntimeError):
    pass


class _NoRedirectHandler(urllib.request.HTTPRedirectHandler):
    """Prevent bearer credentials from being forwarded through redirects."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class KenariClient:
    def __init__(self) -> None:
        self.base_url = os.getenv("KENARI_BASE_URL", "https://kenari.id/v1").rstrip("/")
        try:
            endpoint = urlsplit(self.base_url)
            hostname = (endpoint.hostname or "").lower()
            allowed_host = hostname == "kenari.id"
            allowed_port = endpoint.port in (None, 443)
        except ValueError:
            raise KenariError("KENARI_BASE_URL is invalid") from None
        if (
            endpoint.scheme != "https"
            or not allowed_host
            or not allowed_port
            or endpoint.username is not None
            or endpoint.password is not None
            or endpoint.path != "/v1"
            or endpoint.query
            or endpoint.fragment
        ):
            raise KenariError("KENARI_BASE_URL must be HTTPS on kenari.id with the /v1 path")
        self.api_key = os.getenv("KENARI_API_KEY", "")
        configured_models = os.getenv("KENARI_ALLOWED_MODELS", "")
        self.allowed_models = {item.strip() for item in configured_models.split(",") if item.strip()}
        try:
            self.timeout = int(os.getenv("KENARI_TIMEOUT_SECONDS", "45"))
        except ValueError as exc:
            raise KenariError("KENARI_TIMEOUT_SECONDS must be an integer") from exc
        if not 1 <= self.timeout <= 180:
            raise KenariError("KENARI_TIMEOUT_SECONDS must be between 1 and 180")
        if not self.api_key:
            raise KenariError("KENARI_API_KEY is required; never place the key in source files")

    def _request(self, path: str, payload: dict[str, Any] | None = None) -> dict[str, Any]:
        body = None if payload is None else json.dumps(payload).encode("utf-8")
        request = urllib.request.Request(
            self.base_url + path,
            data=body,
            headers={
                "Authorization": "Bearer " + self.api_key,
                "Accept": "application/json",
                **({"Content-Type": "application/json"} if body is not None else {}),
            },
            method="GET" if body is None else "POST",
        )
        try:
            opener = urllib.request.build_opener(_NoRedirectHandler)
            with opener.open(request, timeout=self.timeout) as response:
                raw = response.read(2_000_001)
                if len(raw) > 2_000_000:
                    raise KenariError("API response exceeded 2 MB safety limit")
                return json.loads(raw.decode("utf-8"))
        except urllib.error.HTTPError as exc:
            # Suppress response bodies; providers may echo sensitive request context.
            raise KenariError(f"Kenari API returned HTTP {exc.code}; response body suppressed") from None
        except (urllib.error.URLError, TimeoutError, json.JSONDecodeError) as exc:
            raise KenariError(f"Kenari request failed: {type(exc).__name__}") from None

    def models(self) -> list[dict[str, Any]]:
        result = self._request("/models")
        data = result.get("data")
        if not isinstance(data, list):
            raise KenariError("Unexpected /models response: expected a data array")
        return [item for item in data if isinstance(item, dict) and isinstance(item.get("id"), str)]

    def complete(self, model: str, prompt: str, max_tokens: int = 700) -> dict[str, Any]:
        if not isinstance(model, str) or not model.strip() or len(model) > 200:
            raise KenariError("An explicit model ID (max 200 characters) is required")
        if model not in self.allowed_models:
            raise KenariError("Model ID is not in the operator-configured KENARI_ALLOWED_MODELS allowlist")
        if not isinstance(prompt, str) or len(prompt) > 12000:
            raise KenariError("Prompt must be a string of at most 12,000 characters")
        if (
            not isinstance(max_tokens, int)
            or isinstance(max_tokens, bool)
            or not 1 <= max_tokens <= 4000
        ):
            raise KenariError("max_tokens must be an integer between 1 and 4000")
        return self._request("/chat/completions", {
            "model": model,
            "messages": [{"role": "user", "content": prompt}],
            "temperature": 0,
            "max_tokens": max_tokens,
        })


def command_models(_: argparse.Namespace) -> int:
    models = KenariClient().models()
    for item in models:
        print(json.dumps({"id": item.get("id"), "owned_by": item.get("owned_by")}, ensure_ascii=False))
    print(f"Total models returned: {len(models)}", file=sys.stderr)
    return 0


def command_benchmark(args: argparse.Namespace) -> int:
    client = KenariClient()
    cases_path = Path(args.cases)
    output_path = Path(args.out)
    if output_path.exists() and not args.append:
        raise KenariError(f"Output already exists: {output_path}; choose another path or pass --append")
    cases = []
    for line_number, line in enumerate(cases_path.read_text(encoding="utf-8").splitlines(), 1):
        if not line.strip():
            continue
        try:
            case = json.loads(line)
        except json.JSONDecodeError as exc:
            raise KenariError(f"Invalid JSON on case line {line_number}: {exc.msg}") from None
        if not isinstance(case, dict) or not isinstance(case.get("id"), str) or not isinstance(case.get("prompt"), str):
            raise KenariError(f"Case line {line_number} requires string id and prompt")
        if len(case["prompt"]) > 12000:
            raise KenariError(f"Case line {line_number} exceeds 12,000 characters")
        cases.append(case)
    if not cases:
        raise KenariError("No benchmark cases found")

    output_path.parent.mkdir(parents=True, exist_ok=True)
    with output_path.open("a" if args.append else "x", encoding="utf-8") as output:
        for case in cases:
            started = time.monotonic()
            record: dict[str, Any] = {
                "case_id": case["id"],
                "model_id": args.model,
                "timestamp": datetime.now(timezone.utc).isoformat(),
                "status": "error",
            }
            try:
                response = client.complete(args.model, case["prompt"], args.max_tokens)
                choices = response.get("choices")
                if not isinstance(choices, list) or not choices:
                    raise KenariError("Response did not contain choices")
                message = choices[0].get("message", {})
                record.update({
                    "status": "completed",
                    "response": message.get("content"),
                    "usage": response.get("usage"),
                })
            except KenariError as exc:
                record["error"] = str(exc)
            record["latency_ms"] = round((time.monotonic() - started) * 1000)
            output.write(json.dumps(record, ensure_ascii=False) + "\n")
            output.flush()
            print(f'{case["id"]}: {record["status"]} ({record["latency_ms"]} ms)')
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="Isolated Kenari model evaluation lab")
    sub = parser.add_subparsers(dest="command", required=True)
    models_parser = sub.add_parser("models", help="List models available to the API key")
    models_parser.set_defaults(func=command_models)
    bench = sub.add_parser("benchmark", help="Run explicit model against JSONL cases")
    bench.add_argument("--model", required=True)
    bench.add_argument("--cases", required=True)
    bench.add_argument("--out", required=True)
    bench.add_argument("--append", action="store_true")
    bench.add_argument("--max-tokens", type=int, default=700)
    bench.set_defaults(func=command_benchmark)
    args = parser.parse_args()
    if getattr(args, "max_tokens", 1) < 1 or getattr(args, "max_tokens", 1) > 4000:
        parser.error("--max-tokens must be between 1 and 4000")
    try:
        return args.func(args)
    except (KenariError, OSError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
