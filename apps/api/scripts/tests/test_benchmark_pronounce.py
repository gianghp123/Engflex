import json
import math
import os
import sys
import tempfile
import unittest
from pathlib import Path

import numpy as np

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import benchmark_pronounce as bp


def make_item(index: int, split: str, speaker: str, human: float, noise: float = 0.0, ridge_lambda_shift: float = 0.0):
    # raw upstream score is an affine function of human*10 plus small noise
    raw = float(np.clip(0.7 * human * 10.0 + 25.0 + noise, 0, 100))
    features = {
        "phoneErrorRate": max(0.0, min(1.0, 1.0 - human / 10.0 + ridge_lambda_shift)),
        "wordErrorRate": max(0.0, min(1.0, 1.05 - human / 10.0)),
        "flaggedShare": 0.2 + 0.05 * (index % 5),
        "editMean": 0.1 + 0.04 * (index % 4),
        "meanWrongConfidence": 0.4 + 0.03 * (index % 3),
        "acousticNorm": raw / 100.0,
        "logLength": 0.1,
        "logLengthKnown": True,
    }
    return {
        "key": f"key-{index}",
        "row": {
            "id": f"row-{index}",
            "split": split,
            "index": index,
            "speaker": speaker,
            "text": f"sentence {index}",
            "total": human,
        },
        "resp": {"differences": {}},
        "features": features,
        "human": float(human),
        "raw_upstream": raw,
    }


def synthetic_items():
    train = [
        make_item(i, "train", f"tr-spk-{i // 2}", 2.0 + (i % 8), noise=((i * 7) % 5 - 2) * 0.4)
        for i in range(24)
    ]
    test = [
        make_item(100 + i, "test", f"te-spk-{i // 2}", 2.0 + (i % 8), noise=((i * 3) % 5 - 2) * 0.4)
        for i in range(20)
    ]
    return train, test


def bootstrap_diff(mean, lo, hi):
    return {"mean": mean, "ci_low": lo, "ci_high": hi}


class BenchmarkPronounceTests(unittest.TestCase):
    def test_official_split_preserves_split_and_reports_metadata(self):
        train, test = synthetic_items()
        items = train + test
        got_train, got_test = bp.official_split(items)
        self.assertEqual(len(got_train), len(train))
        self.assertEqual(len(got_test), len(test))
        self.assertTrue(all(item["row"]["split"] == "train" for item in got_train))
        self.assertTrue(all(item["row"]["split"] == "test" for item in got_test))
        summary = bp.split_summary(items)
        self.assertEqual(summary["train"]["rows"], 24)
        self.assertEqual(summary["test"]["rows"], 20)
        self.assertEqual(summary["speaker_overlap"], 0)
        self.assertEqual(summary["text_overlap"], 0)

    def test_fit_and_predict_models_cover_three_approaches(self):
        train, test = synthetic_items()
        models = bp.fit_models(train, ridge_lambda=1.0)
        self.assertEqual(set(models), {"affine", "ridge_7"})
        preds = bp.predict_models(models, test)
        self.assertEqual(set(preds), {"raw", "affine", "ridge_7"})
        human = [item["human"] for item in test]
        raw_metrics = bp.metrics_for_predictions(test, preds["raw"])
        affine_metrics = bp.metrics_for_predictions(test, preds["affine"])
        ridge_metrics = bp.metrics_for_predictions(test, preds["ridge_7"])
        self.assertLess(affine_metrics["mae"], raw_metrics["mae"])
        self.assertLess(ridge_metrics["mae"], raw_metrics["mae"])
        self.assertTrue(all(0.0 <= p <= 100.0 for p in preds["affine"]))
        self.assertTrue(all(0.0 <= p <= 100.0 for p in preds["ridge_7"]))
        self.assertEqual(len(preds["raw"]), len(test))

    def test_grouped_cv_reports_metrics_and_coefficient_stability(self):
        train, _ = synthetic_items()
        report = bp.cross_validate_within_train(
            train, k=4, repeats=2, seed=7, ridge_lambda=1.0
        )
        self.assertEqual(set(report["models"]), {"raw", "affine", "ridge_7"})
        for model in report["models"].values():
            self.assertIn("spearman", model)
            self.assertIn("mae", model)
            self.assertIn("mean", model["spearman"])
            self.assertIn("sd", model["mae"])
        coeffs = report["coefficient_stability"]
        for name in bp.sb.FEATURES:
            self.assertIn(name, coeffs)
            self.assertIn("mean", coeffs[name])
            self.assertIn("sd", coeffs[name])
            self.assertIn("positive_rate", coeffs[name])
        self.assertGreaterEqual(coeffs[bp.sb.FEATURES[0]]["positive_rate"], 0.0)
        self.assertLessEqual(coeffs[bp.sb.FEATURES[0]]["positive_rate"], 1.0)

    def test_repeated_speaker_splits_are_speaker_disjoint_and_deterministic(self):
        train, _ = synthetic_items()
        first = bp.repeated_speaker_splits(train, repeats=5, seed=11, ridge_lambda=1.0)
        second = bp.repeated_speaker_splits(train, repeats=5, seed=11, ridge_lambda=1.0)
        self.assertEqual(first, second)
        self.assertEqual(set(first["models"]), {"raw", "affine", "ridge_7"})
        self.assertEqual(first["repeats"], 5)
        self.assertIn("coefficient_stability", first)

    def test_artifact_roundtrip_diff_and_evaluation(self):
        train, test = synthetic_items()
        models = bp.fit_models(train, ridge_lambda=1.0)
        artifact = bp.artifact_from_models(models, metadata={"trained_split": "official-train"})
        check_same = bp.artifact_parameter_delta(artifact, models)
        self.assertLess(check_same["max_abs_delta"], 1e-12)
        different = json.loads(json.dumps(artifact))
        different["weights"][bp.sb.FEATURES[0]] += 0.5
        check_diff = bp.artifact_parameter_delta(different, models)
        self.assertAlmostEqual(check_diff["max_abs_delta"], 0.5, places=9)
        self.assertFalse(check_diff["matches"])
        bad_knots = json.loads(json.dumps(artifact))
        bad_knots["knots"][1]["score"] = 90.0
        self.assertFalse(bp.artifact_parameter_delta(bad_knots, models)["matches"])
        not_fitted = json.loads(json.dumps(artifact))
        not_fitted["fitted"] = False
        self.assertFalse(bp.artifact_parameter_delta(not_fitted, models)["matches"])
        preds = bp.predict_with_artifact(different, test)
        self.assertEqual(len(preds), len(test))
        self.assertTrue(all(0.0 <= p <= 100.0 for p in preds))

    def test_calibration_write_gate_requires_supported_evidence_or_force(self):
        self.assertTrue(bp.calibration_write_allowed({"calibration_supported": True}))
        self.assertFalse(bp.calibration_write_allowed({"calibration_supported": False}))
        self.assertTrue(bp.calibration_write_allowed({"calibration_supported": False}, force=True))

    def test_artifact_scoring_parity_with_go_pinned_clean_fixture(self):
        artifact = json.loads(bp.CALIBRATION.read_text())
        fixture = Path(__file__).resolve().parents[2] / "internal/voice/tests/testdata/container_pronunciation_clean.json"
        resp = json.loads(fixture.read_text())
        features = bp.sb.extract_features(resp)
        features["upstreamScore"] = bp.sb.baseline_upstream(features, resp)
        self.assertEqual(bp.score_with_artifact(features, artifact), 78.12)

    def test_fit_models_handles_missing_duration_rows(self):
        train, test = synthetic_items()
        train[0]["features"]["logLengthKnown"] = False
        train[0]["features"]["logLength"] = 0.0
        test[0]["features"]["logLengthKnown"] = False
        models = bp.fit_models(train)
        preds = bp.predict_models(models, test)
        self.assertTrue(all(0.0 <= p <= 100.0 for p in preds["ridge_7"]))

    def test_affine_artifact_roundtrip_and_scoring(self):
        train, test = synthetic_items()
        models = bp.fit_models(train)
        artifact = bp.affine_artifact_from_models(models, metadata={"model": "affine"})
        self.assertEqual(bp.artifact_kind(artifact), "affine")
        self.assertTrue(bp.artifact_parameter_delta(artifact, models)["matches"])
        preds = bp.predict_with_artifact(artifact, test)
        self.assertEqual(len(preds), len(test))
        direct = [
            bp.sb.predict_affine(item["raw_upstream"], models["affine"]["slope"], models["affine"]["intercept"])
            for item in test
        ]
        for got, expected in zip(preds, direct):
            self.assertAlmostEqual(got, round(expected, 2), delta=0.011)

    def test_select_calibration_model_defaults_to_affine_unless_ridge_proven(self):
        def diff(mean, lo, hi):
            return {"mean": mean, "ci_low": lo, "ci_high": hi}

        base = {
            "affine_minus_raw_mae": diff(-8.0, -12.0, -4.0),
            "ridge_minus_raw_mae": diff(-8.2, -12.2, -4.2),
            "ridge_minus_affine_mae": diff(-0.2, -1.0, 0.5),
            "ridge_minus_affine_spearman": diff(0.0, -0.02, 0.02),
            "ridge_minus_raw_spearman": diff(0.0, -0.02, 0.02),
            "affine_minus_raw_spearman": diff(0.0, -0.02, 0.02),
        }
        self.assertEqual(bp.select_calibration_model(base)["selected_model"], "affine")
        ridge_wins = dict(base)
        ridge_wins["ridge_minus_affine_mae"] = diff(-1.0, -2.0, -0.2)
        ridge_wins["ridge_minus_affine_spearman"] = diff(0.01, 0.0, 0.02)
        self.assertEqual(bp.select_calibration_model(ridge_wins)["selected_model"], "ridge_7")
        raw_wins = dict(base)
        raw_wins["affine_minus_raw_mae"] = diff(0.0, -1.0, 1.0)
        raw_wins["ridge_minus_raw_mae"] = diff(0.0, -1.0, 1.0)
        selection = bp.select_calibration_model(raw_wins)
        self.assertEqual(selection["selected_model"], "raw")
        self.assertFalse(selection["calibration_supported"])

    def test_duration_coverage_is_reported(self):
        train, _ = synthetic_items()
        train[0]["features"]["logLengthKnown"] = False
        coverage = bp.duration_coverage(train)
        self.assertEqual(coverage["rows"], len(train))
        self.assertEqual(coverage["logLengthMissing"], 1)
        self.assertEqual(coverage["logLengthKnown"], len(train) - 1)
        self.assertLess(coverage["coverage"], 1.0)

    def test_role_summary_reports_counts_and_overlaps(self):
        train, test = synthetic_items()
        validation = [dict(item, row=dict(item["row"], role="validation", speaker="val-spk-0")) for item in test[:5]]
        train = [dict(item, row=dict(item["row"], role="train")) for item in train]
        test = [dict(item, row=dict(item["row"], role="test")) for item in test[5:]]
        summary = bp.role_summary(train + validation + test)
        self.assertEqual(summary["roles"]["validation"]["rows"], 5)
        self.assertEqual(summary["speaker_overlap"]["train_validation"], 0)
        self.assertEqual(summary["speaker_overlap"]["train_test"], 0)
        self.assertEqual(summary["speaker_overlap"]["validation_test"], 0)

    def test_fit_piecewise_knots_is_monotone_with_anchors(self):
        ratings = np.array([3.0, 3.5, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0])
        humans = np.array([4.0, 3.0, 5.0, 5.0, 6.0, 7.0, 8.0, 9.0])
        knots = bp.fit_piecewise_knots(ratings, humans, knot_count=4)
        self.assertEqual(knots[0], {"rating": 0.0, "score": 0.0})
        self.assertEqual(knots[-1], {"rating": 10.0, "score": 100.0})
        scores = [knot["score"] for knot in knots]
        ratings_k = [knot["rating"] for knot in knots]
        self.assertEqual(scores, sorted(scores))
        self.assertEqual(ratings_k, sorted(ratings_k))
        self.assertEqual(len(ratings_k), len(set(ratings_k)))
        self.assertAlmostEqual(bp.piecewise_predict(np.array([0.0]), knots)[0], 0.0)
        self.assertAlmostEqual(bp.piecewise_predict(np.array([10.0]), knots)[0], 100.0)
        mid = bp.piecewise_predict(np.array([5.0]), knots)[0]
        self.assertGreater(mid, 0.0)
        self.assertLess(mid, 100.0)

    def test_band_breakdown_reports_bias_and_monotonic_means(self):
        train, _ = synthetic_items()
        items = train[:15]
        preds = [it["human"] * 10.0 + (2.0 if it["human"] < 5 else -1.0) for it in items]
        report = bp.evaluate_predictions(items, preds)
        self.assertEqual(report["global"]["n"], 15)
        self.assertIn("0-2", report["bands"])
        self.assertIn("mae", report["bands"]["0-2"])
        self.assertIn("bias", report["bands"]["0-2"])
        self.assertIn("band_mean_monotonic", report)
        self.assertIn("mae", report["global"])
        self.assertIn("spearman", report["global"])

    def test_select_validation_method_uses_worst_band_before_global_mae(self):
        def result(global_mae, band_mae):
            return {
                "metrics": {
                    "global": {"mae": global_mae, "spearman": 0.7, "n": 100},
                    "bands": {
                        "0-2": {"n": 0},
                        "3-4": {"n": 10, "mae": band_mae[0], "bias": 0.0},
                        "5-6": {"n": 20, "mae": band_mae[1], "bias": 0.0},
                        "7-8": {"n": 50, "mae": band_mae[2], "bias": 0.0},
                        "9-10": {"n": 20, "mae": band_mae[3], "bias": 0.0},
                    },
                    "band_mean_monotonic": True,
                }
            }
        results = {
            "affine": result(8.0, [15.0, 5.0, 5.0, 20.0]),
            "ridge_7": result(9.0, [8.0, 6.0, 6.0, 9.0]),
        }
        selection = bp.select_validation_method(results)
        self.assertEqual(selection["selected_method"], "ridge_7")

    def test_select_validation_method_aggregates_validation_and_cv_ranks(self):
        def result(global_mae, spearman, worst_band):
            return {
                "metrics": {
                    "global": {"mae": global_mae, "spearman": spearman, "n": 100},
                    "bands": {
                        "0-2": {"n": 0},
                        "3-4": {"n": 10, "mae": worst_band, "bias": 0.0},
                        "5-6": {"n": 20, "mae": 5.0, "bias": 0.0},
                        "7-8": {"n": 50, "mae": 5.0, "bias": 0.0},
                        "9-10": {"n": 20, "mae": 6.0, "bias": 0.0},
                    },
                    "band_mean_monotonic": True,
                }
            }
        validation = {
            "affine": result(8.0, 0.82, 15.0),
            "ridge_7": result(8.2, 0.82, 16.0),
        }
        cv_study = {
            "methods": {
                "affine": {
                    "pooled_oof": {"mae": {"mean": 9.0, "sd": 0.6},
                                   "spearman": {"mean": 0.60, "sd": 0.01}},
                    "fold_stability": {"mae": {"sd": 2.5}},
                },
                "ridge_7": {
                    "pooled_oof": {"mae": {"mean": 8.4, "sd": 0.2},
                                   "spearman": {"mean": 0.64, "sd": 0.01}},
                    "fold_stability": {"mae": {"sd": 1.1}},
                },
            }
        }
        selection = bp.select_validation_method(validation, cv_study=cv_study)
        self.assertEqual(selection["selected_method"], "ridge_7")
        self.assertIn("rank_sum", selection["ranking"][0])
        self.assertIn("criterion_ranks", selection["ranking"][0])

    def test_piecewise_artifact_scores_with_learned_knots(self):
        train, test = synthetic_items()
        models = bp.fit_models(train)
        knots = [
            {"rating": 0.0, "score": 0.0},
            {"rating": 5.0, "score": 40.0},
            {"rating": 8.0, "score": 85.0},
            {"rating": 10.0, "score": 100.0},
        ]
        artifact = bp.artifact_from_models(models, metadata={"model": "piecewise"})
        artifact["model"] = "ridge_7_piecewise"
        artifact["knots"] = knots
        self.assertEqual(bp.artifact_kind(artifact), "ridge_7_piecewise")
        ratings = bp.ridge_ratings(models, test)
        expected = bp.piecewise_predict(ratings, knots)
        got = bp.predict_with_artifact(artifact, test)
        for a, b in zip(got, expected):
            self.assertAlmostEqual(a, round(float(b), 2), delta=0.011)

    def test_decision_summary_requires_evidence(self):
        def diff(mean, lo, hi):
            return bootstrap_diff(mean, lo, hi)

        base = {
            "affine_minus_raw_mae": diff(-9.0, -13.0, -4.0),
            "ridge_minus_raw_mae": diff(-10.0, -14.0, -5.0),
            "ridge_minus_affine_mae": diff(-0.2, -1.5, 0.9),
            "ridge_minus_affine_spearman": diff(0.005, -0.02, 0.03),
            "ridge_minus_raw_spearman": diff(0.01, -0.01, 0.03),
        }
        summary = bp.decision_summary(base)
        self.assertTrue(summary["calibration_supported"])
        self.assertFalse(summary["ridge_over_affine_established"])
        self.assertFalse(summary["affine_over_ridge_established"])

        ridge_wins = dict(base)
        ridge_wins["ridge_minus_affine_mae"] = diff(-1.5, -2.5, -0.5)
        ridge_wins["ridge_minus_affine_spearman"] = diff(0.02, 0.005, 0.04)
        ridge_summary = bp.decision_summary(ridge_wins)
        self.assertTrue(ridge_summary["ridge_over_affine_established"])
        self.assertEqual(ridge_summary["recommendation"], "ridge_7")

        affine_wins = dict(base)
        affine_wins["ridge_minus_affine_mae"] = diff(1.5, 0.5, 2.5)
        affine_summary = bp.decision_summary(affine_wins)
        self.assertTrue(affine_summary["affine_over_ridge_established"])
        self.assertEqual(affine_summary["recommendation"], "affine")

        raw_wins = dict(base)
        raw_wins["affine_minus_raw_mae"] = diff(0.0, -1.0, 2.0)
        raw_wins["ridge_minus_raw_mae"] = diff(0.0, -1.0, 2.0)
        raw_summary = bp.decision_summary(raw_wins)
        self.assertFalse(raw_summary["calibration_supported"])
        self.assertEqual(raw_summary["recommendation"], "raw")

    def test_report_writes_json(self):
        report = {"ok": True, "nested": {"value": 1.5}}
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "report.json"
            bp.write_report(path, report)
            loaded = json.loads(path.read_text())
            self.assertEqual(loaded, report)

    def test_enrich_items_computes_features_human_and_raw(self):
        resp = {
            "acoustic_distance": 3.0,
            "reference_duration_ms": 1000,
            "learner_duration_ms": 1000,
            "differences": {
                "phoneme_error_rate": 0.2,
                "word_error_rate": 0.25,
                "expected_phones": [["a"], ["b"]],
                "words_with_errors": ["a"],
                "errors": [],
            },
        }
        item = {"key": "k", "row": {"split": "train", "speaker": "s", "id": "r", "total": 7}, "resp": resp}
        enriched = bp.enrich_items([item])[0]
        self.assertEqual(enriched["human"], 7.0)
        self.assertIn("phoneErrorRate", enriched["features"])
        self.assertAlmostEqual(
            enriched["raw_upstream"],
            bp.sb.baseline_upstream(enriched["features"], resp),
        )


if __name__ == "__main__":
    unittest.main()
