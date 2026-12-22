# Copyright 2025 NAEOS contributors
# SPDX-License-Identifier: Apache-2.0

import importlib.util
import os
import unittest
from pathlib import Path
from unittest.mock import patch

module_path = Path(__file__).with_name("__main__.py")
spec = importlib.util.spec_from_file_location("kenari_lab", module_path)
kenari_lab = importlib.util.module_from_spec(spec)
spec.loader.exec_module(kenari_lab)
KenariClient = kenari_lab.KenariClient
KenariError = kenari_lab.KenariError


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
