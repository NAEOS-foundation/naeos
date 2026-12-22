import json
import os
import unittest
from unittest.mock import patch

from experiments.kenari_model_lab.__main__ import KenariClient, KenariError


class ClientValidationTests(unittest.TestCase):
    def test_requires_api_key(self):
        with patch.dict(os.environ, {"KENARI_API_KEY": ""}, clear=False):
            with self.assertRaises(KenariError):
                KenariClient()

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
