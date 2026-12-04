import sys
import unittest
import urllib.error
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import check_media_policies


class ProbeTests(unittest.TestCase):
    def test_expected_status_rules(self):
        self.assertTrue(check_media_policies.is_ok("json", 403))
        self.assertTrue(check_media_policies.is_ok("json", 404))
        self.assertFalse(check_media_policies.is_ok("json", 200))
        self.assertTrue(check_media_policies.is_ok("media", 200))
        self.assertTrue(check_media_policies.is_ok("media", 206))
        self.assertFalse(check_media_policies.is_ok("media", 403))

    def test_unknown_kind_is_rejected(self):
        with self.assertRaises(ValueError):
            check_media_policies.probe("http://localhost:9000/x", "bundle")

    def test_connection_error_is_a_clean_probe_failure(self):
        with patch.object(
            check_media_policies.urllib.request,
            "urlopen",
            side_effect=urllib.error.URLError("refused"),
        ):
            with self.assertRaises(SystemExit):
                check_media_policies.probe("http://localhost:9000/x", "media")


if __name__ == "__main__":
    unittest.main()
