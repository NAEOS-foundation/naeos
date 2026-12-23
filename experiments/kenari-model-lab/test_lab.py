# Copyright 2025 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0

import importlib.util
import io
import os
import urllib.error
import unittest
from pathlib import Path
from unittest.mock import patch

module_path = Path(__file__).with_name("__main__.py")
spec = importlib.util.spec_from_file_location("kenari_lab", module_path)
kenari_lab = importlib.util.module_from_spec(spec)
spec.loader.exec_module(kenari_lab)
KenariClient = kenari_lab.KenariClient
KenariError = kenari_lab.KenariError
NoRedirectHandler = kenari_lab._NoRedirectHandler


class ClientValidationTests(unittest.TestCase):
    def test_requires_api_key(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": ""}, clear=False):
            with self.assertRaises(KenariError):
                KenariClient()

    def test_rejects_untrusted_api_host(self):
        with patch.dict(os.environ, {
            "KENARI_API_KEY": "test",
            "KENARI_BASE_URL": "https://attacker.example/v1",
        }, clear=True):
            with self.assertRaises(KenariError):
                KenariClient()

    def test_rejects_unapproved_kenari_subdomain(self):
        with patch.dict(os.environ, {
            "KENARI_API_KEY": "test",
            "KENARI_BASE_URL": "https://attacker.kenari.id/v1",
        }, clear=True):
            with self.assertRaises(KenariError):
                KenariClient()

    def test_rejects_insecure_api_scheme(self):
        with patch.dict(os.environ, {
            "KENARI_API_KEY": "test",
            "KENARI_BASE_URL": "http://kenari.id/v1",
        }, clear=True):
            with self.assertRaises(KenariError):
                KenariClient()

    def test_accepts_default_trusted_endpoint(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": "test"}, clear=True):
            self.assertEqual(KenariClient().base_url, "https://kenari.id/v1")

    def test_redirects_are_rejected(self):
        handler = NoRedirectHandler()
        result = handler.redirect_request(
            None, None, 302, "Found", {}, "https://attacker.example/steal"
        )
        self.assertIsNone(result)

    def test_api_errors_do_not_expose_credentials_or_response_body(self):
        api_key = "mock-api-key"
        response_body = b"provider echoed mock-api-key"
        error = urllib.error.HTTPError(
            "https://kenari.id/v1/models",
            401,
            "Unauthorized",
            {},
            io.BytesIO(response_body),
        )

        class FailingOpener:
            def open(self, request, timeout):
                raise error

        with patch.dict(os.environ, {"KENARI_API_KEY": api_key}, clear=True):
            client = KenariClient()
            with patch.object(
                kenari_lab.urllib.request,
                "build_opener",
                return_value=FailingOpener(),
            ):
                with self.assertRaises(KenariError) as raised:
                    client.models()

        message = str(raised.exception)
        self.assertIn("HTTP 401", message)
        self.assertNotIn(api_key, message)
        self.assertNotIn(response_body.decode(), message)

    def test_timeout_bounds(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": "test", "KENARI_TIMEOUT_SECONDS": "0"}):
            with self.assertRaises(KenariError):
                KenariClient()

    def test_model_id_is_explicit(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": "test"}):
            client = KenariClient()
            with self.assertRaises(KenariError):
                client.complete("", "test prompt")


if __name__ == "__main__":
    unittest.main()
