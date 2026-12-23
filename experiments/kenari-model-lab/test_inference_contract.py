# Copyright 2025 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0

import importlib.util
import os
import unittest
from pathlib import Path
from unittest.mock import patch

module_path = Path(__file__).with_name("__main__.py")
spec = importlib.util.spec_from_file_location("kenari_lab_v11", module_path)
kenari_lab = importlib.util.module_from_spec(spec)
spec.loader.exec_module(kenari_lab)
KenariClient = kenari_lab.KenariClient
KenariError = kenari_lab.KenariError


class KenariInferenceContractTests(unittest.TestCase):
    def make_client(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": "test-key", "KENARI_ALLOWED_MODELS": "model-a"}, clear=True):
            return KenariClient()

    def test_rejects_unapproved_kenari_subdomain(self):
        with patch.dict(os.environ, {
            "KENARI_API_KEY": "test",
            "KENARI_BASE_URL": "https://attacker.kenari.id/v1",
        }, clear=True):
            with self.assertRaises(KenariError):
                KenariClient()

    def test_models_requires_data_array(self):
        client = self.make_client()
        with patch.object(client, "_request", return_value={"data": "not-an-array"}):
            with self.assertRaisesRegex(KenariError, "data array"):
                client.models()

    def test_models_filters_malformed_entries(self):
        client = self.make_client()
        with patch.object(
            client,
            "_request",
            return_value={"data": [{"id": "model-a"}, {"id": 7}, "invalid", {"name": "missing-id"}]},
        ):
            self.assertEqual(client.models(), [{"id": "model-a"}])

    def test_complete_sends_explicit_model_and_bounded_request(self):
        client = self.make_client()
        expected = {"choices": [{"message": {"content": "proposal"}}]}
        with patch.object(client, "_request", return_value=expected) as request:
            result = client.complete("model-a", "synthetic prompt", max_tokens=128)
        self.assertEqual(result, expected)
        request.assert_called_once_with(
            "/chat/completions",
            {
                "model": "model-a",
                "messages": [{"role": "user", "content": "synthetic prompt"}],
                "temperature": 0,
                "max_tokens": 128,
            },
        )

    def test_complete_rejects_missing_or_oversized_model_id(self):
        client = self.make_client()
        with self.assertRaises(KenariError):
            client.complete("", "synthetic prompt")
        with self.assertRaises(KenariError):
            client.complete("m" * 201, "synthetic prompt")

    def test_complete_rejects_out_of_range_request_bounds(self):
        client = self.make_client()
        with patch.object(client, "_request") as request:
            for max_tokens in (0, 4001, True):
                with self.subTest(max_tokens=max_tokens):
                    with self.assertRaises(KenariError):
                        client.complete("model-a", "synthetic prompt", max_tokens=max_tokens)
            with self.assertRaises(KenariError):
                client.complete("model-a", "p" * 12001)
        request.assert_not_called()

    def test_complete_rejects_unknown_model_id_before_provider_request(self):
        client = self.make_client()
        with patch.object(client, "_request") as request:
            for model_id in ("model-not-approved", "model-a "):
                with self.subTest(model_id=model_id):
                    with self.assertRaisesRegex(KenariError, "allowlist"):
                        client.complete(model_id, "synthetic prompt")
        request.assert_not_called()

    def test_complete_rejects_model_when_allowlist_is_empty(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": "test-key"}, clear=True):
            client = KenariClient()
        with patch.object(client, "_request") as request:
            with self.assertRaisesRegex(KenariError, "allowlist"):
                client.complete("model-a", "synthetic prompt")
        request.assert_not_called()


if __name__ == "__main__":
    unittest.main()
