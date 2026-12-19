import importlib.util
import sys
from pathlib import Path
import unittest

from psycopg.types.json import Jsonb

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
spec = importlib.util.spec_from_file_location(
    "import_study4_previews",
    Path(__file__).resolve().parents[1] / "import_study4_previews.py",
)
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class FakeCursor:
    def __init__(self):
        self.calls = []

    def execute(self, query, params):
        self.calls.append((query, params))
        return type("Result", (), {"fetchone": lambda self: ("test-uuid",)})()


class ImportStudy4PreviewsTests(unittest.TestCase):
    def test_insert_seeded_test_is_published(self):
        cursor = FakeCursor()
        content = {"testId": "study4_6854", "title": "TOEIC Test 3", "assets": []}

        inserted = module.insert_test(cursor, "category-id", content, "toeic-lr-collection-1-test-3")

        self.assertEqual("test-uuid", inserted)
        query, params = cursor.calls[0]
        self.assertIn("INSERT INTO exam_tests", query)
        self.assertIn("'published'", query)
        self.assertEqual(
            ("category-id", "study4_6854", "toeic-lr-collection-1-test-3", "TOEIC Test 3"),
            params[:4],
        )
        self.assertIsInstance(params[4], Jsonb)
        self.assertEqual(content, params[4].obj)


if __name__ == "__main__":
    unittest.main()
