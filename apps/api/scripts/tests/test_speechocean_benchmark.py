import json
import math
import sys
import tempfile
import unittest
from pathlib import Path

import numpy as np

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import speechocean_benchmark as sb


class FeatureTests(unittest.TestCase):
    def test_feature_extraction_matches_go_fixture(self):
        fixture = Path(__file__).resolve().parents[2] / "internal/voice/tests/testdata/container_pronunciation.json"
        resp = json.loads(fixture.read_text())
        f = sb.extract_features(resp)
        expected = {
            "phoneErrorRate": 1.125,
            "wordErrorRate": 1.4286,
            "flaggedShare": 1.0,
            "editMean": 1.0,
            "meanWrongConfidence": 0.942125,
            "acousticNorm": 16.55 / 7,
            "logLength": 0.0,
        }
        for key, value in expected.items():
            self.assertAlmostEqual(value, f[key], places=9)

    def test_feature_extraction_missing_durations_is_known_false(self):
        resp = {
            "acoustic_distance": 0,
            "differences": {
                "phoneme_error_rate": 0.0,
                "word_error_rate": 0.0,
                "expected_phones": [["a"]],
                "words_with_errors": [],
                "errors": [],
            },
        }
        f = sb.extract_features(resp)
        self.assertFalse(f["logLengthKnown"])
        self.assertEqual(f["logLength"], 0.0)
        resp["reference_duration_ms"] = 1000
        resp["learner_duration_ms"] = 2000
        f2 = sb.extract_features(resp)
        self.assertTrue(f2["logLengthKnown"])
        self.assertAlmostEqual(f2["logLength"], math.log(2.0))


class ModelTests(unittest.TestCase):
    def test_affine_recovers_line_and_clips(self):
        x = np.array([0.0, 25.0, 50.0, 100.0])
        y = 2.0 * x + 5.0
        slope, intercept = sb.fit_affine(x, y)
        self.assertAlmostEqual(slope, 2.0, places=9)
        self.assertAlmostEqual(intercept, 5.0, places=9)
        self.assertAlmostEqual(sb.predict_affine(0.0, slope, intercept), 5.0, places=9)
        self.assertEqual(sb.predict_affine(60.0, 2.0, 0.0), 100.0)
        self.assertEqual(sb.predict_affine(-60.0, 2.0, 0.0), 0.0)

    def test_ridge_fits_linear_data(self):
        x = np.array([[-1.0], [0.0], [1.0]])
        y = np.array([-1.0, 0.0, 1.0])
        intercept, weights, means, sds = sb.fit_ridge(x, y, lam=0.01)
        self.assertAlmostEqual(means[0], 0.0)
        self.assertAlmostEqual(sds[0], math.sqrt(2.0 / 3.0), places=9)
        self.assertAlmostEqual(intercept, 0.0, places=9)
        # z^T z = 3, z^T y = sqrt(6), so w = sqrt(6) / (3 + lam)
        self.assertAlmostEqual(weights[0], (math.sqrt(6.0) / 3.01), places=9)
        pred = sb.ridge_predict_vector(np.array([1.0]), intercept, weights, means, sds)
        # z=1.2247, w=sqrt(6)/3.01 → rating ~0.9967, scaled to 0..100
        self.assertAlmostEqual(pred, 9.96678, places=3)
        self.assertAlmostEqual(
            sb.ridge_rating_vector(np.array([1.0]), intercept, weights, means, sds),
            0.996678,
            places=5,
        )

    def test_ridge_skips_unknown_log_length_in_features(self):
        x = np.array([
            [0.4, 0.5, 1.0, 0.0, 0.0, 0.0, 0.1],
            [0.5, 0.5, 1.0, 0.0, 0.0, 0.0, 0.2],
            [0.6, 0.5, 1.0, 0.0, 0.0, 0.0, 0.3],
        ])
        y = np.array([5.0, 4.0, 6.0])
        intercept, weights, means, sds = sb.fit_ridge(x, y)
        f = {
            "phoneErrorRate": 0.5,
            "wordErrorRate": 0.5,
            "flaggedShare": 1.0,
            "editMean": 0.0,
            "meanWrongConfidence": 0.0,
            "acousticNorm": 0.0,
            "logLength": 0.0,
            "logLengthKnown": False,
        }
        with_known = dict(f, logLengthKnown=True, logLength=10.0)
        pred_unknown = sb.predict_ridge(f, intercept, weights, means, sds)
        self.assertTrue(0.0 <= pred_unknown <= 100.0)
        # unknown must ignore the log length value entirely
        self.assertEqual(pred_unknown, sb.predict_ridge(dict(f, logLength=123.0), intercept, weights, means, sds))
        self.assertNotEqual(pred_unknown, sb.predict_ridge(with_known, intercept, weights, means, sds))


class SplitAndCacheTests(unittest.TestCase):
    def _item(self, speaker, score, split="train"):
        return {
            "row": {"speaker": speaker, "total": score, "split": split, "text": f"{speaker}-{score}", "id": f"{speaker}-{score}"},
            "human": float(score),
        }

    def test_grouped_folds_keep_speakers_whole_and_balance(self):
        items = []
        for sp, n in [("a", 4), ("b", 3), ("c", 2), ("d", 1), ("e", 2)]:
            items.extend(self._item(sp, i + 1) for i in range(n))
        folds = sb.speaker_grouped_folds(items, k=2, seed=42)
        self.assertEqual(len(folds), 2)
        seen = {}
        for index, fold in enumerate(folds):
            for item in fold:
                sp = item["row"]["speaker"]
                if sp in seen:
                    self.assertEqual(seen[sp], index, "a speaker was split across folds")
                seen[sp] = index
        self.assertEqual(set(seen), {"a", "b", "c", "d", "e"})
        sizes = sorted(len(f) for f in folds)
        self.assertEqual(sum(sizes), len(items))
        self.assertLessEqual(sizes[1] - sizes[0], 4)

    def test_match_cache_preserves_row_metadata(self):
        rows = [
            {"key": "k1", "split": "train", "speaker": "s1", "text": "A", "total": 5},
            {"key": "k2", "split": "test", "speaker": "s2", "text": "B", "total": 9},
        ]
        cache = {"k1": {"score": 1}, "k2": {"score": 2}, "orphan": {"score": 3}}
        items, stats = sb.match_cache(rows, cache)
        self.assertEqual(len(items), 2)
        by_key = {item["key"]: item for item in items}
        self.assertEqual(by_key["k1"]["row"]["split"], "train")
        self.assertEqual(by_key["k2"]["row"]["speaker"], "s2")
        self.assertEqual(stats["unmatched_cache_keys"], 1)
        self.assertEqual(stats["duplicate_row_keys"], 0)

    def test_cluster_bootstrap_is_deterministic(self):
        items = [
            {"row": {"speaker": "a"}, "value": 1.0},
            {"row": {"speaker": "a"}, "value": 3.0},
            {"row": {"speaker": "b"}, "value": 5.0},
            {"row": {"speaker": "c"}, "value": 7.0},
        ]

        def stat(sample):
            vals = [it["value"] for it in sample]
            return {"mean": float(np.mean(vals))}

        first = sb.cluster_bootstrap(items, stat, reps=50, seed=7)
        second = sb.cluster_bootstrap(items, stat, reps=50, seed=7)
        self.assertEqual(first, second)
        self.assertLessEqual(first["mean"]["ci_low"], first["mean"]["mean"])
        self.assertGreaterEqual(first["mean"]["ci_high"], first["mean"]["mean"])
        self.assertGreater(first["mean"]["mean"], 2.5)
        self.assertLess(first["mean"]["mean"], 5.5)

    def test_match_cache_skips_error_entries(self):
        rows = [
            {"key": "k1", "split": "train", "speaker": "s1", "text": "A", "total": 5},
            {"key": "k2", "split": "test", "speaker": "s2", "text": "B", "total": 9},
        ]
        cache = {"k1": {"differences": {}}, "k2": {"__error__": "timeout"}}
        items, stats = sb.match_cache(rows, cache)
        self.assertEqual(len(items), 1)
        self.assertEqual(items[0]["key"], "k1")
        self.assertEqual(stats["error_cache_keys"], 1)

    def test_engine_cache_key_depends_on_engine_hash(self):
        a = sb.engine_cache_key("engine-a", b"audio", "TEXT")
        b = sb.engine_cache_key("engine-b", b"audio", "TEXT")
        self.assertNotEqual(a, b)
        self.assertEqual(a, sb.engine_cache_key("engine-a", b"audio", "TEXT"))

    def test_engine_lock_loads_and_hashes(self):
        fingerprint, digest = sb.load_engine_lock()
        self.assertEqual(fingerprint["openpronounce"]["version"], "0.3.0")
        self.assertEqual(len(digest), 64)
        self.assertEqual(digest, sb.load_engine_lock()[1])

    def test_cache_document_supports_legacy_and_v2(self):
        with tempfile.TemporaryDirectory() as tmp:
            legacy_path = Path(tmp) / "legacy.json"
            legacy_path.write_text(json.dumps({"k": {"differences": {}}}))
            responses, metadata = sb.load_cache_document(legacy_path)
            self.assertEqual(responses, {"k": {"differences": {}}})
            self.assertIsNone(metadata)

            v2_path = Path(tmp) / "v2.json"
            payload = {
                "schema": 2,
                "engine": {"fingerprint_hash": "abc"},
                "responses": {"ek": {"differences": {}}},
            }
            v2_path.write_text(json.dumps(payload))
            responses, metadata = sb.load_cache_document(v2_path)
            self.assertEqual(responses, {"ek": {"differences": {}}})
            self.assertEqual(metadata["engine"]["fingerprint_hash"], "abc")

    def test_match_cache_can_use_engine_key(self):
        rows = [
            {"key": "legacy", "engine_key": "engine-k", "split": "train",
             "speaker": "s1", "text": "A", "total": 5, "id": "row-a"},
        ]
        items, stats = sb.match_cache(rows, {"engine-k": {"differences": {}}}, key_field="engine_key")
        self.assertEqual(len(items), 1)
        self.assertEqual(items[0]["key"], "engine-k")
        self.assertEqual(stats["matched_rows"], 1)

    def test_build_three_way_manifest_is_speaker_disjoint(self):
        rows = []
        for split, n_speakers in (("train", 40), ("test", 20)):
            for speaker_index in range(n_speakers):
                for row_index in range(2):
                    index = len(rows)
                    rows.append(
                        {
                            "id": f"{split}-{speaker_index}-{row_index}",
                            "split": split,
                            "speaker": f"{split}-s{speaker_index}",
                            "text": "HELLO WORLD",
                            "total": float((speaker_index + row_index) % 11),
                            "key": f"k-{index}",
                            "audio_len": 1000,
                        }
                    )
        manifest = sb.build_three_way_manifest(
            rows, train_speakers=4, validation_speakers=2, test_speakers=4, seed=762
        )
        roles = manifest["roles"]
        self.assertEqual(len(roles["train"]), 8)
        self.assertEqual(len(roles["validation"]), 4)
        self.assertEqual(len(roles["test"]), 8)
        role_speakers = {role: set(manifest["speakers"][role]) for role in roles}
        self.assertFalse(role_speakers["train"] & role_speakers["validation"])
        self.assertFalse(role_speakers["train"] & role_speakers["test"])
        self.assertFalse(role_speakers["validation"] & role_speakers["test"])
        selected = sb.select_manifest_rows(rows, manifest)
        self.assertEqual(len(selected), 20)
        self.assertEqual({row["role"] for row in selected}, {"train", "validation", "test"})

    def test_fill_v2_cache_noop_when_complete(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "cache_v2.json"
            fingerprint, digest = sb.load_engine_lock()
            sb.write_cache_document(path, {"engine-key": {"differences": {}}}, fingerprint, digest)
            rows = [{"id": "file:0", "text": "A", "engine_key": "engine-key"}]
            responses, stats = sb.fill_v2_cache(
                "http://127.0.0.1:1", rows, path, fingerprint, digest
            )
            self.assertEqual(responses, {"engine-key": {"differences": {}}})
            self.assertEqual(stats, {"scored": 0, "errors": 0, "missing_before": 0})

    def test_fill_cache_is_noop_when_all_keys_present(self):
        rows = [{"key": "k1", "id": "file:0", "text": "A"}]
        cache = {"k1": {"differences": {}}}
        got, stats = sb.fill_cache("http://127.0.0.1:1", rows, Path("/nonexistent/cache.json"), cache)
        self.assertEqual(got, cache)
        self.assertEqual(stats, {"scored": 0, "errors": 0})

    def test_legacy_sample_selection_is_deterministic(self):
        rows = []
        for index in range(30):
            rows.append(
                {
                    "id": f"id-{index}",
                    "split": "train",
                    "speaker": f"s{index % 5}",
                    "text": " ".join(["word"] * (1 + index % 7)),
                    "total": float(index % 5),
                    "key": f"key-{index}",
                    "audio_len": 1000 + index * 1000,
                }
            )
        first = sb.select_legacy_sample(rows, max_words=6, limit=20, seed=762)
        second = sb.select_legacy_sample(rows, max_words=6, limit=20, seed=762)
        self.assertEqual(first, second)
        self.assertEqual(len(first), 20)
        for row in first:
            self.assertLessEqual(len(row["text"].split()), 6)
            self.assertLessEqual(row["audio_len"], 300_000)

    def test_display_path_is_relative_to_apps_api(self):
        path = sb.HERE.parent / "scripts" / "data" / "x.json"
        self.assertEqual(sb.display_path(path), "scripts/data/x.json")
        outside = Path("/tmp/outside-file.json")
        self.assertEqual(sb.display_path(outside), "/tmp/outside-file.json")

    def test_dataset_provenance_fields_exist(self):
        self.assertEqual(len(sb.FEATURES), 7)
        self.assertIsInstance(sb.DATASET_REVISION, str)
        self.assertNotEqual(sb.cache_key(b"abc", "HELLO"), sb.cache_key(b"abd", "HELLO"))
        self.assertNotEqual(sb.cache_key(b"abc", "HELLO"), sb.cache_key(b"abc", "HELLO!"))


if __name__ == "__main__":
    unittest.main()
