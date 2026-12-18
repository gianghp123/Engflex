#!/usr/bin/env python3
"""SpeechOcean762 pronunciation-score calibration benchmark.

Design:
- preserves the official train/test split from the parquet files;
- compares raw OpenPronounce score, affine 2-parameter calibration and Ridge-7;
- uses speaker-grouped CV and repeated speaker-disjoint splits *inside official
  train* for validation/stability, never for tuning on official test;
- reports speaker-clustered paired bootstrap CIs for differences;
- can inspect (and optionally explicitly regenerate) calibration.json.

Run via:
  make benchmark-pronounce ARGS="--report ../../docs/benchmark/pronounce.json"
or directly:
  uv run --with pyarrow --with numpy --with requests --with huggingface_hub \
      scripts/benchmark_pronounce.py --report ../../docs/benchmark/pronounce.json

Requires the frozen response cache (legacy cache is gitignored); pass
`--fill-cache` to score the frozen 278-row sample through a running container.
"""
from __future__ import annotations

import argparse
import json
import math
import os
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any

import numpy as np

import speechocean_benchmark as sb

HERE = Path(__file__).resolve().parent
FIXTURE = HERE.parent / "internal" / "voice" / "tests" / "testdata" / "container_pronunciation.json"
CALIBRATION = HERE.parent / "internal" / "voice" / "calibration" / "calibration.json"
SCORE_BANDS = ((0, 2), (3, 4), (5, 6), (7, 8), (9, 10))
PIECEWISE_KNOT_COUNTS = (3, 5, 7)


def parity_check() -> None:
    """The Python extractor must reproduce the Go fixture numbers exactly."""
    if not FIXTURE.exists():
        raise SystemExit(f"parity fixture missing: {FIXTURE}")
    resp = json.loads(FIXTURE.read_text())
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
        if abs(float(f[key]) - value) >= 1e-9:
            raise AssertionError((key, f[key], value))


def enrich_items(items: list[dict[str, Any]]) -> list[dict[str, Any]]:
    out = []
    for item in items:
        enriched = dict(item)
        features = sb.extract_features(item["resp"])
        enriched["features"] = features
        enriched["human"] = float(item["row"]["total"])
        enriched["raw_upstream"] = sb.baseline_upstream(features, item["resp"])
        enriched["features"]["upstreamScore"] = enriched["raw_upstream"]
        out.append(enriched)
    return out


def official_split(items: list[dict[str, Any]]) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    return (
        [item for item in items if item["row"]["split"] == "train"],
        [item for item in items if item["row"]["split"] == "test"],
    )


def _split_stats(items: list[dict[str, Any]]) -> dict[str, int]:
    return {
        "rows": len(items),
        "speakers": len({item["row"]["speaker"] for item in items}),
        "unique_texts": len({item["row"]["text"] for item in items}),
    }


def split_summary(items: list[dict[str, Any]]) -> dict[str, Any]:
    train, test = official_split(items)
    train_speakers = {item["row"]["speaker"] for item in train}
    test_speakers = {item["row"]["speaker"] for item in test}
    train_texts = {item["row"]["text"] for item in train}
    test_texts = {item["row"]["text"] for item in test}
    return {
        "total_rows": len(items),
        "train": _split_stats(train),
        "test": _split_stats(test),
        "speaker_overlap": len(train_speakers & test_speakers),
        "text_overlap": len(train_texts & test_texts),
        "unique_speakers": len(train_speakers | test_speakers),
        "unique_texts": len(train_texts | test_texts),
    }


def _ridge_design_matrix(items: list[dict[str, Any]]) -> np.ndarray:
    """Feature matrix with missing logLength imputed to the known-column mean.

    Inference skips the logLength term (z=0) when durations are absent; fitting
    uses the same neutral value instead of treating absence as a measured zero.
    """
    matrix = np.asarray([[item["features"][name] for name in sb.FEATURES] for item in items], dtype=float)
    log_index = sb.FEATURES.index("logLength")
    known = [bool(item["features"].get("logLengthKnown", True)) for item in items]
    if any(not value for value in known):
        known_values = matrix[[i for i, value in enumerate(known) if value], log_index]
        fill = float(known_values.mean()) if len(known_values) else 0.0
        for index, value in enumerate(known):
            if not value:
                matrix[index, log_index] = fill
    return matrix


def fit_models(train: list[dict[str, Any]], ridge_lambda: float = 1.0) -> dict[str, Any]:
    if len(train) < 2:
        raise ValueError("need at least two training rows")
    raw = np.asarray([item["raw_upstream"] for item in train], dtype=float)
    y10 = np.asarray([item["human"] * 10.0 for item in train], dtype=float)
    slope, intercept = sb.fit_affine(raw, y10)
    x = _ridge_design_matrix(train)
    y = np.asarray([item["human"] for item in train], dtype=float)
    ridge_intercept, weights, means, sds = sb.fit_ridge(x, y, lam=ridge_lambda)
    return {
        "affine": {"slope": slope, "intercept": intercept},
        "ridge_7": {
            "intercept": ridge_intercept,
            "weights": weights,
            "means": means,
            "sds": sds,
            "lambda": ridge_lambda,
        },
    }


def predict_models(models: dict[str, Any], items: list[dict[str, Any]]) -> dict[str, list[float]]:
    affine = models["affine"]
    ridge = models["ridge_7"]
    return {
        "raw": [float(item["raw_upstream"]) for item in items],
        "affine": [
            sb.predict_affine(item["raw_upstream"], affine["slope"], affine["intercept"])
            for item in items
        ],
        "ridge_7": [
            sb.predict_ridge(item["features"], ridge["intercept"], ridge["weights"], ridge["means"], ridge["sds"])
            for item in items
        ],
    }


def metrics_for_predictions(items: list[dict[str, Any]], predictions: list[float]) -> dict[str, float]:
    return sb.metrics([item["human"] for item in items], predictions)


def _mean_sd(values: list[float]) -> dict[str, float]:
    arr = np.asarray(values, dtype=float)
    return {
        "mean": float(arr.mean()) if len(arr) else 0.0,
        "sd": float(arr.std(ddof=1)) if len(arr) > 1 else 0.0,
    }


def _coefficient_stability(weights: list[np.ndarray], intercepts: list[float]) -> dict[str, Any]:
    matrix = np.asarray(weights, dtype=float)
    out: dict[str, Any] = {}
    for index, name in enumerate(sb.FEATURES):
        values = matrix[:, index]
        out[name] = {
            "mean": float(values.mean()),
            "sd": float(values.std(ddof=1)) if len(values) > 1 else 0.0,
            "positive_rate": float(np.mean(values > 0)),
        }
    out["intercept"] = {
        "mean": float(np.mean(intercepts)) if intercepts else 0.0,
        "sd": float(np.std(intercepts, ddof=1)) if len(intercepts) > 1 else 0.0,
    }
    return out


def duration_coverage(items: list[dict[str, Any]]) -> dict[str, Any]:
    total = len(items)
    known = sum(1 for item in items if item["features"].get("logLengthKnown", True))
    return {
        "rows": total,
        "logLengthKnown": known,
        "logLengthMissing": total - known,
        "coverage": (known / total) if total else 0.0,
    }


def cross_validate_within_train(train: list[dict[str, Any]], k: int = 5, repeats: int = 5,
                                seed: int = 7, ridge_lambda: float = 1.0) -> dict[str, Any]:
    per_repeat: dict[str, list[dict[str, float]]] = defaultdict(list)
    weights: list[np.ndarray] = []
    intercepts: list[float] = []
    for repeat in range(repeats):
        folds = sb.speaker_grouped_folds(train, k=k, seed=seed + repeat)
        oof: dict[str, list[float]] = defaultdict(list)
        humans: list[float] = []
        for fold in folds:
            fold_ids = {id(item) for item in fold}
            fit_rows = [item for item in train if id(item) not in fold_ids]
            if len(fit_rows) < 2 or not fold:
                continue
            models = fit_models(fit_rows, ridge_lambda)
            predictions = predict_models(models, fold)
            humans.extend(item["human"] for item in fold)
            for name, values in predictions.items():
                oof[name].extend(values)
            weights.append(models["ridge_7"]["weights"])
            intercepts.append(float(models["ridge_7"]["intercept"]))
        if humans:
            for name, values in oof.items():
                per_repeat[name].append(sb.metrics(humans, values))
    models_summary = {}
    for name, rows in per_repeat.items():
        models_summary[name] = {
            "spearman": _mean_sd([row["spearman"] for row in rows]),
            "mae": _mean_sd([row["mae"] for row in rows]),
        }
    return {
        "folds": k,
        "repeats": repeats,
        "seed": seed,
        "ridge_lambda": ridge_lambda,
        "fit_protocol": {
            "standardization": "computed inside each fold from training rows only",
            "lambda_fixed": ridge_lambda,
            "lambda_tuned": False,
            "missing_log_length": "training rows imputed to known-column mean; inference skips term",
        },
        "models": models_summary,
        "coefficient_stability": _coefficient_stability(weights, intercepts),
    }


def repeated_speaker_splits(train: list[dict[str, Any]], repeats: int = 100,
                            seed: int = 7, ridge_lambda: float = 1.0) -> dict[str, Any]:
    speakers = sorted({item["row"]["speaker"] for item in train})
    if len(speakers) < 2:
        raise ValueError("need at least two speakers for speaker-disjoint splits")
    by_speaker = {speaker: [item for item in train if item["row"]["speaker"] == speaker] for speaker in speakers}
    rng = np.random.default_rng(seed)
    per_model: dict[str, list[dict[str, float]]] = defaultdict(list)
    weights: list[np.ndarray] = []
    intercepts: list[float] = []
    actual = 0
    for _ in range(repeats):
        shuffled = list(speakers)
        rng.shuffle(shuffled)
        half = len(shuffled) // 2
        fit_rows = [item for speaker in shuffled[:half] for item in by_speaker[speaker]]
        test_rows = [item for speaker in shuffled[half:] for item in by_speaker[speaker]]
        if len(fit_rows) < 2 or not test_rows:
            continue
        models = fit_models(fit_rows, ridge_lambda)
        predictions = predict_models(models, test_rows)
        human = [item["human"] for item in test_rows]
        for name, values in predictions.items():
            per_model[name].append(sb.metrics(human, values))
        weights.append(models["ridge_7"]["weights"])
        intercepts.append(float(models["ridge_7"]["intercept"]))
        actual += 1
    models_summary = {}
    for name, rows in per_model.items():
        models_summary[name] = {
            "spearman": _mean_sd([row["spearman"] for row in rows]),
            "mae": _mean_sd([row["mae"] for row in rows]),
        }
    return {
        "repeats": actual,
        "seed": seed,
        "ridge_lambda": ridge_lambda,
        "fit_protocol": {
            "standardization": "computed inside each split from training rows only",
            "lambda_fixed": ridge_lambda,
            "lambda_tuned": False,
        },
        "models": models_summary,
        "coefficient_stability": _coefficient_stability(weights, intercepts),
    }


def artifact_from_models(models: dict[str, Any], metadata: dict[str, Any] | None = None) -> dict[str, Any]:
    ridge = models["ridge_7"]
    artifact: dict[str, Any] = {
        "fitted": True,
        "model": "ridge_7",
        "intercept": float(ridge["intercept"]),
        "weights": {name: float(value) for name, value in zip(sb.FEATURES, ridge["weights"])},
        "means": {name: float(value) for name, value in zip(sb.FEATURES, ridge["means"])},
        "sds": {name: float(value) for name, value in zip(sb.FEATURES, ridge["sds"])},
        "knots": [{"rating": 0.0, "score": 0.0}, {"rating": 10.0, "score": 100.0}],
    }
    if metadata:
        artifact["provenance"] = metadata
    return artifact


def affine_artifact_from_models(models: dict[str, Any], metadata: dict[str, Any] | None = None) -> dict[str, Any]:
    affine = models["affine"]
    artifact: dict[str, Any] = {
        "fitted": True,
        "model": "affine",
        "slope": float(affine["slope"]),
        "intercept": float(affine["intercept"]),
        "knots": [{"rating": 0.0, "score": 0.0}, {"rating": 10.0, "score": 100.0}],
    }
    if metadata:
        artifact["provenance"] = metadata
    return artifact


def artifact_kind(artifact: dict[str, Any]) -> str:
    model = artifact.get("model")
    if model == "affine":
        return "affine"
    if model in ("ridge_7_piecewise", "ridge_piecewise"):
        return "ridge_7_piecewise"
    return "ridge_7"


def artifact_parameter_delta(artifact: dict[str, Any], models: dict[str, Any],
                             expected_knots: list[dict[str, float]] | None = None) -> dict[str, Any]:
    kind = artifact_kind(artifact)
    reference = (
        affine_artifact_from_models(models) if kind == "affine" else artifact_from_models(models)
    )
    if expected_knots is not None:
        reference = dict(reference)
        reference["knots"] = expected_knots
    fitted_matches = bool(artifact.get("fitted")) == bool(reference["fitted"])
    artifact_knots = artifact.get("knots") or []
    reference_knots = reference["knots"]
    knots_match = len(artifact_knots) == len(reference_knots)
    max_knot_delta: float | None = 0.0
    if knots_match:
        for left, right in zip(artifact_knots, reference_knots):
            for field in ("rating", "score"):
                max_knot_delta = max(
                    max_knot_delta,
                    abs(float(left.get(field, 0.0)) - float(right[field])),
                )
    else:
        max_knot_delta = None
    if kind == "affine":
        deltas = {
            "slope": abs(float(artifact.get("slope", 0.0)) - reference["slope"]),
            "intercept": abs(float(artifact.get("intercept", 0.0)) - reference["intercept"]),
        }
    else:
        deltas = {
            "intercept": abs(float(artifact.get("intercept", 0.0)) - reference["intercept"]),
        }
        for group in ("weights", "means", "sds"):
            for name in sb.FEATURES:
                deltas[f"{group}.{name}"] = abs(
                    float((artifact.get(group) or {}).get(name, 0.0)) - reference[group][name]
                )
    max_key = max(deltas, key=deltas.get)
    max_abs_delta = float(deltas[max_key])
    matches = (
        fitted_matches
        and knots_match
        and max_abs_delta < 1e-9
        and (max_knot_delta is not None and max_knot_delta < 1e-9)
    )
    return {
        "kind": kind,
        "max_abs_delta": max_abs_delta,
        "max_field": max_key,
        "fields": deltas,
        "fitted_matches": fitted_matches,
        "knots_match": knots_match,
        "max_knot_delta": max_knot_delta,
        "matches": matches,
    }


def _interpolate_knots(knots: list[dict[str, float]], rating: float) -> float:
    if not knots:
        return 0.0
    if rating <= knots[0]["rating"]:
        return sb.clip(knots[0]["score"])
    for index in range(1, len(knots)):
        if rating <= knots[index]["rating"]:
            left, right = knots[index - 1], knots[index]
            span = right["rating"] - left["rating"]
            if span == 0:
                return sb.clip(right["score"])
            t = (rating - left["rating"]) / span
            return sb.clip(left["score"] + t * (right["score"] - left["score"]))
    return sb.clip(knots[-1]["score"])


def _round_score(score: float) -> float:
    return math.floor(sb.clip(score) * 100.0 + 0.5) / 100.0


def score_with_artifact(features: dict[str, Any], artifact: dict[str, Any]) -> float:
    if not artifact.get("fitted") or not artifact.get("knots"):
        return 0.0
    if artifact_kind(artifact) == "affine":
        up = features.get("upstreamScore")
        if up is None:
            up = sb.baseline_upstream(
                {
                    "phoneErrorRate": float(features.get("phoneErrorRate", 0.0)),
                    "wordErrorRate": float(features.get("wordErrorRate", 0.0)),
                },
                {"acoustic_distance": 0.0},
            )
        return _round_score(float(artifact.get("slope", 0.0)) * float(up) + float(artifact.get("intercept", 0.0)))
    rating = float(artifact["intercept"])
    for name in sb.FEATURES:
        if name == "logLength" and not features.get("logLengthKnown", True):
            continue
        sd = float((artifact.get("sds") or {}).get(name, 0.0))
        mean = float((artifact.get("means") or {}).get(name, 0.0))
        value = float(features[name])
        z = (value - mean) / sd if sd != 0 else 0.0
        rating += float((artifact.get("weights") or {}).get(name, 0.0)) * z
    score = _interpolate_knots(artifact["knots"], rating)
    return _round_score(score)


def predict_with_artifact(artifact: dict[str, Any], items: list[dict[str, Any]]) -> list[float]:
    out = []
    kind = artifact_kind(artifact)
    for item in items:
        features = item["features"]
        if kind == "affine" and "upstreamScore" not in features and "raw_upstream" in item:
            features = dict(features, upstreamScore=item["raw_upstream"])
        out.append(score_with_artifact(features, artifact))
    return out


def ridge_ratings(models: dict[str, Any], items: list[dict[str, Any]]) -> list[float]:
    ridge = models["ridge_7"]
    return [
        sb.ridge_rating(item["features"], ridge["intercept"], ridge["weights"], ridge["means"], ridge["sds"])
        for item in items
    ]


def oof_ridge_ratings(items: list[dict[str, Any]], k: int = 5, seed: int = 7,
                      ridge_lambda: float = 1.0) -> list[float]:
    ratings: dict[int, float] = {}
    for fold in sb.speaker_grouped_folds(items, k=k, seed=seed):
        fold_ids = {id(item) for item in fold}
        fit_rows = [item for item in items if id(item) not in fold_ids]
        if len(fit_rows) < 2 or not fold:
            continue
        models = fit_models(fit_rows, ridge_lambda)
        for item, rating in zip(fold, ridge_ratings(models, fold)):
            ratings[id(item)] = rating
    return [ratings.get(id(item), float("nan")) for item in items]


def fit_piecewise_knots(ratings: list[float] | np.ndarray, human: list[float] | np.ndarray,
                        knot_count: int = 5) -> list[dict[str, float]]:
    """Fit a monotone piecewise-linear rating->score map from OOF data only."""
    r = np.asarray(ratings, dtype=float)
    h = np.asarray(human, dtype=float) * 10.0
    if len(r) != len(h) or len(r) < knot_count or knot_count < 2:
        raise ValueError("invalid ratings/human/knot_count")
    order = np.argsort(r, kind="mergesort")
    bins = np.array_split(order, knot_count)
    xs: list[float] = []
    ys: list[float] = []
    ws: list[int] = []
    for indexes in bins:
        if not len(indexes):
            continue
        x = float(np.mean(r[indexes]))
        y = float(np.mean(h[indexes]))
        if xs and abs(x - xs[-1]) < 1e-12:
            total = ws[-1] + len(indexes)
            ys[-1] = (ys[-1] * ws[-1] + y * len(indexes)) / total
            ws[-1] = total
        else:
            xs.append(x)
            ys.append(y)
            ws.append(len(indexes))
    # Pool adjacent violators on weighted bin means -> non-decreasing knot scores.
    blocks: list[list[Any]] = []
    for value, weight in zip(ys, ws):
        blocks.append([value * weight, weight, [weight]])
        while len(blocks) >= 2:
            left, right = blocks[-2], blocks[-1]
            if left[0] / left[1] <= right[0] / right[1] + 1e-15:
                break
            blocks.pop()
            blocks.pop()
            blocks.append([left[0] + right[0], left[1] + right[1], left[2] + right[2]])
    fitted: list[float] = []
    for sum_wy, sum_w, counts in blocks:
        fitted.extend([sum_wy / sum_w] * len(counts))
    knots = [
        {"rating": float(x), "score": float(sb.clip(y))}
        for x, y in zip(xs, fitted)
    ]
    if knots[0]["rating"] > 1e-9:
        knots.insert(0, {"rating": 0.0, "score": 0.0})
    if knots[-1]["rating"] < 10.0 - 1e-9:
        knots.append({"rating": 10.0, "score": 100.0})
    return knots


def piecewise_predict(ratings: list[float] | np.ndarray, knots: list[dict[str, float]]) -> np.ndarray:
    if not knots:
        return np.zeros(len(ratings), dtype=float)
    xs = [float(knot["rating"]) for knot in knots]
    ys = [float(knot["score"]) for knot in knots]
    return np.clip(np.interp(np.asarray(ratings, dtype=float), xs, ys), 0.0, 100.0)


def evaluate_predictions(items: list[dict[str, Any]], predictions: list[float] | np.ndarray) -> dict[str, Any]:
    human = np.asarray([item["human"] for item in items], dtype=float)
    pred = np.asarray(predictions, dtype=float)
    if len(human) == 0:
        return {"global": {"n": 0, "mae": 0.0, "spearman": 0.0}, "bands": {}, "band_mean_monotonic": True}
    global_metrics = {
        "n": len(human),
        "mae": float(np.mean(np.abs(human * 10.0 - pred))),
        "spearman": sb.spearman(human, pred),
    }
    bands: dict[str, Any] = {}
    means: list[float] = []
    for lo, hi in SCORE_BANDS:
        indexes = [i for i, value in enumerate(human) if lo <= value <= hi]
        key = f"{lo}-{hi}"
        if not indexes:
            bands[key] = {"n": 0}
            continue
        h = human[indexes] * 10.0
        p = pred[indexes]
        pred_mean = float(np.mean(p))
        means.append(pred_mean)
        bands[key] = {
            "n": len(indexes),
            "human_mean": float(np.mean(h)),
            "pred_mean": pred_mean,
            "mae": float(np.mean(np.abs(h - p))),
            "bias": float(np.mean(p - h)),
        }
    monotonic = all(means[i] <= means[i + 1] + 1e-9 for i in range(len(means) - 1))
    return {"global": global_metrics, "bands": bands, "band_mean_monotonic": bool(monotonic)}


def _method_complexity(name: str) -> tuple[int, int]:
    if name == "raw":
        return 0, 0
    if name == "affine":
        return 1, 0
    if name == "ridge_7":
        return 2, 0
    if name.startswith("ridge_piecewise_k"):
        try:
            return 3, int(name.rsplit("k", 1)[1])
        except ValueError:
            return 3, 0
    return 4, 0


def cross_validate_methods(train: list[dict[str, Any]], k: int = 5, repeats: int = 5,
                           seed: int = 7, ridge_lambda: float = 1.0,
                           knot_counts: tuple[int, ...] = PIECEWISE_KNOT_COUNTS,
                           inner_folds: int = 5) -> dict[str, Any]:
    methods = ["raw", "affine", "ridge_7"] + [
        f"ridge_piecewise_k{count}" for count in knot_counts
    ]
    repeat_metrics: dict[str, list[dict[str, Any]]] = {name: [] for name in methods}
    fold_metrics: dict[str, list[dict[str, float]]] = {name: [] for name in methods}
    id_to_index = {id(item): index for index, item in enumerate(train)}
    for repeat in range(repeats):
        folds = sb.speaker_grouped_folds(train, k=k, seed=seed + repeat)
        predictions: dict[str, list[float | None]] = {
            name: [None] * len(train) for name in methods
        }
        for fold_index, fold in enumerate(folds):
            fold_ids = {id(item) for item in fold}
            fit_rows = [item for item in train if id(item) not in fold_ids]
            if len(fit_rows) < 2 or not fold:
                continue
            models = fit_models(fit_rows, ridge_lambda)
            base_predictions = predict_models(models, fold)
            for method in ("raw", "affine", "ridge_7"):
                for item, value in zip(fold, base_predictions[method]):
                    predictions[method][id_to_index[id(item)]] = float(value)
            inner_folds_rows = sb.speaker_grouped_folds(
                fit_rows, k=inner_folds, seed=seed + repeat * 1000 + fold_index
            )
            inner_ratings: dict[int, float] = {}
            for inner_fold in inner_folds_rows:
                inner_ids = {id(item) for item in inner_fold}
                inner_fit = [item for item in fit_rows if id(item) not in inner_ids]
                if len(inner_fit) < 2 or not inner_fold:
                    continue
                inner_models = fit_models(inner_fit, ridge_lambda)
                for item, rating in zip(inner_fold, ridge_ratings(inner_models, inner_fold)):
                    inner_ratings[id(item)] = rating
            fit_ratings = [inner_ratings[id(item)] for item in fit_rows]
            fit_humans = [item["human"] for item in fit_rows]
            fold_ratings = ridge_ratings(models, fold)
            for count in knot_counts:
                knots = fit_piecewise_knots(fit_ratings, fit_humans, count)
                method = f"ridge_piecewise_k{count}"
                for item, value in zip(fold, piecewise_predict(fold_ratings, knots)):
                    predictions[method][id_to_index[id(item)]] = float(value)
            for method in methods:
                values = [predictions[method][id_to_index[id(item)]] for item in fold]
                metrics = evaluate_predictions(fold, values)
                fold_metrics[method].append({
                    "mae": metrics["global"]["mae"],
                    "spearman": metrics["global"]["spearman"],
                })
        for method in methods:
            values = [value if value is not None else 0.0 for value in predictions[method]]
            repeat_metrics[method].append(evaluate_predictions(train, values))

    summary: dict[str, Any] = {}
    for method in methods:
        repeats_rows = repeat_metrics[method]
        band_summary: dict[str, Any] = {}
        band_keys = [f"{lo}-{hi}" for lo, hi in SCORE_BANDS]
        for key in band_keys:
            present = [row["bands"][key] for row in repeats_rows if row["bands"].get(key, {}).get("n")]
            if not present:
                band_summary[key] = {"n": 0}
                continue
            band_summary[key] = {
                "n": int(present[0]["n"]),
                "human_mean": float(np.mean([row["human_mean"] for row in present])),
                "mae": _mean_sd([row["mae"] for row in present]),
                "bias": _mean_sd([row["bias"] for row in present]),
                "pred_mean": _mean_sd([row["pred_mean"] for row in present]),
            }
        summary[method] = {
            "pooled_oof": {
                "mae": _mean_sd([row["global"]["mae"] for row in repeats_rows]),
                "spearman": _mean_sd([row["global"]["spearman"] for row in repeats_rows]),
                "bands": band_summary,
                "band_mean_monotonic_rate": float(np.mean([
                    row["band_mean_monotonic"] for row in repeats_rows
                ])),
            },
            "fold_stability": {
                "mae": _mean_sd([row["mae"] for row in fold_metrics[method]]),
                "spearman": _mean_sd([row["spearman"] for row in fold_metrics[method]]),
                "mae_values": [float(row["mae"]) for row in fold_metrics[method]],
                "spearman_values": [float(row["spearman"]) for row in fold_metrics[method]],
                "folds": len(fold_metrics[method]),
            },
        }
    return {
        "folds": k,
        "repeats": repeats,
        "seed": seed,
        "ridge_lambda": ridge_lambda,
        "knot_counts": list(knot_counts),
        "inner_folds": inner_folds,
        "protocol": {
            "grouping": "speaker-disjoint outer and inner folds",
            "piecewise_knots": "learned from inner out-of-fold Ridge ratings only",
            "standardization": "fit inside each fold on training rows only",
            "lambda_tuned": False,
        },
        "methods": summary,
    }


def evaluate_validation_methods(train: list[dict[str, Any]], validation: list[dict[str, Any]],
                                cv_folds: int = 5, seed: int = 7, ridge_lambda: float = 1.0,
                                knot_counts: tuple[int, ...] = PIECEWISE_KNOT_COUNTS) -> dict[str, Any]:
    models = fit_models(train, ridge_lambda)
    base = predict_models(models, validation)
    results: dict[str, Any] = {}
    for name in ("raw", "affine", "ridge_7"):
        results[name] = {
            "metrics": evaluate_predictions(validation, base[name]),
            "predictions": base[name],
        }
    train_oof = oof_ridge_ratings(train, cv_folds, seed, ridge_lambda)
    validation_ratings = ridge_ratings(models, validation)
    for count in knot_counts:
        knots = fit_piecewise_knots(train_oof, [item["human"] for item in train], count)
        predictions = piecewise_predict(validation_ratings, knots).tolist()
        results[f"ridge_piecewise_k{count}"] = {
            "metrics": evaluate_predictions(validation, predictions),
            "predictions": predictions,
            "knots": knots,
        }
    return results


def select_validation_method(results: dict[str, Any],
                              cv_study: dict[str, Any] | None = None) -> dict[str, Any]:
    ranked = []
    for name, entry in results.items():
        metrics = entry["metrics"]
        bands = [value for value in metrics["bands"].values() if value.get("n", 0) > 0]
        max_band_mae = max((value["mae"] for value in bands), default=0.0)
        complexity, knots = _method_complexity(name)
        row = {
            "method": name,
            "band_mean_monotonic": bool(metrics.get("band_mean_monotonic", False)),
            "max_band_mae": float(max_band_mae),
            "global_mae": float(metrics["global"]["mae"]),
            "global_spearman": float(metrics["global"]["spearman"]),
            "complexity": complexity,
            "knots": knots,
        }
        if cv_study is not None and name in cv_study.get("methods", {}):
            cv_entry = cv_study["methods"][name]
            row.update({
                "cv_mae": float(cv_entry["pooled_oof"]["mae"]["mean"]),
                "cv_mae_sd": float(cv_entry["pooled_oof"]["mae"]["sd"]),
                "cv_spearman": float(cv_entry["pooled_oof"]["spearman"]["mean"]),
                "cv_fold_mae_sd": float(cv_entry["fold_stability"]["mae"]["sd"]),
            })
        ranked.append(row)
    if cv_study is not None:
        criteria = (
            ("global_mae", False),
            ("global_spearman", True),
            ("max_band_mae", False),
            ("cv_mae", False),
            ("cv_mae_sd", False),
            ("cv_spearman", True),
            ("cv_fold_mae_sd", False),
        )
        available = [
            (key, higher_better) for key, higher_better in criteria
            if all(key in row for row in ranked)
        ]
        ranks: dict[str, int] = {row["method"]: 0 for row in ranked}
        criterion_ranks: dict[str, dict[str, int]] = {key: {} for key, _ in available}
        for key, higher_better in available:
            ordered = sorted(
                ranked,
                key=lambda row: (
                    -row[key] if higher_better else row[key],
                    row["method"],
                ),
            )
            for index, row in enumerate(ordered, start=1):
                ranks[row["method"]] += index
                criterion_ranks[key][row["method"]] = index
        for row in ranked:
            row["rank_sum"] = ranks[row["method"]]
            row["criterion_ranks"] = {
                key: criterion_ranks[key][row["method"]] for key, _ in available
            }
        ranked.sort(key=lambda row: (
            not row["band_mean_monotonic"],
            row["rank_sum"],
            row["max_band_mae"],
            row["complexity"],
            row["knots"],
            row["method"],
        ))
        rule = (
            "validation+train-CV only: require monotone band means, then aggregate ranks over "
            "validation MAE/Spearman/worst-band MAE and train-CV MAE/SD/Spearman/fold stability; "
            "tie-break worst-band MAE, complexity and knot count"
        )
    else:
        ranked.sort(key=lambda row: (
            not row["band_mean_monotonic"],
            row["max_band_mae"],
            row["global_mae"],
            row["complexity"],
            row["knots"],
            row["method"],
        ))
        rule = (
            "validation-only: require monotone band mean predictions, then minimize "
            "worst-band MAE; tie-break global MAE, model complexity and knot count"
        )
    return {
        "selected_method": ranked[0]["method"],
        "rule": rule,
        "ranking": ranked,
    }


def artifact_report(artifact_path: Path, models: dict[str, Any], test_items: list[dict[str, Any]],
                    expected_model: str = "ridge_7",
                    expected_knots: list[dict[str, float]] | None = None) -> dict[str, Any]:
    report: dict[str, Any] = {
        "path": sb.display_path(artifact_path),
        "exists": artifact_path.exists(),
        "matches_official_train_refit": False,
    }
    if not artifact_path.exists():
        return report
    raw = artifact_path.read_text()
    artifact = json.loads(raw)
    kind = artifact_kind(artifact)
    delta = artifact_parameter_delta(artifact, models, expected_knots=expected_knots)
    metrics = metrics_for_predictions(test_items, predict_with_artifact(artifact, test_items))
    report.update(
        {
            "sha256": sb.sha256_file(artifact_path),
            "fitted": bool(artifact.get("fitted")),
            "kind": kind,
            "matches_selected_model": kind == expected_model,
            "parameter_delta": delta,
            "matches_official_train_refit": delta["matches"] and kind == expected_model,
            "official_test_metrics": metrics,
        }
    )
    return report


def evaluate_models_on(train: list[dict[str, Any]], test: list[dict[str, Any]],
                       ridge_lambda: float = 1.0, bootstrap_reps: int = 2000,
                       seed: int = 7) -> dict[str, Any]:
    if not train or not test:
        raise ValueError("train/test split is empty")
    models = fit_models(train, ridge_lambda)
    predictions = predict_models(models, test)
    point_metrics = {
        name: metrics_for_predictions(test, values) for name, values in predictions.items()
    }
    by_key = {
        name: {item["key"]: value for item, value in zip(test, values)}
        for name, values in predictions.items()
    }

    def statistic(sample: list[dict[str, Any]]) -> dict[str, float]:
        human = [item["human"] for item in sample]
        metrics = {
            name: sb.metrics(human, [by_key[name][item["key"]] for item in sample])
            for name in predictions
        }
        out = {}
        for name, values in metrics.items():
            out[f"{name}_spearman"] = values["spearman"]
            out[f"{name}_mae"] = values["mae"]
        out["affine_minus_raw_mae"] = metrics["affine"]["mae"] - metrics["raw"]["mae"]
        out["ridge_minus_raw_mae"] = metrics["ridge_7"]["mae"] - metrics["raw"]["mae"]
        out["ridge_minus_affine_mae"] = metrics["ridge_7"]["mae"] - metrics["affine"]["mae"]
        out["ridge_minus_affine_spearman"] = metrics["ridge_7"]["spearman"] - metrics["affine"]["spearman"]
        out["ridge_minus_raw_spearman"] = metrics["ridge_7"]["spearman"] - metrics["raw"]["spearman"]
        out["affine_minus_raw_spearman"] = metrics["affine"]["spearman"] - metrics["raw"]["spearman"]
        return out

    boot = sb.cluster_bootstrap(test, statistic, reps=bootstrap_reps, seed=seed)
    bootstrap_models: dict[str, dict[str, Any]] = {}
    for name in predictions:
        bootstrap_models[name] = {
            "spearman": boot[f"{name}_spearman"],
            "mae": boot[f"{name}_mae"],
        }
    differences = {
        key: boot[key]
        for key in (
            "affine_minus_raw_mae",
            "ridge_minus_raw_mae",
            "ridge_minus_affine_mae",
            "ridge_minus_affine_spearman",
            "ridge_minus_raw_spearman",
            "affine_minus_raw_spearman",
        )
        if key in boot
    }
    return {
        "train": _split_stats(train),
        "test": _split_stats(test),
        "models": point_metrics,
        "bootstrap": {"models": bootstrap_models, "differences": differences},
        "models_fit": {
            "affine": models["affine"],
            "ridge_7": {
                "intercept": float(models["ridge_7"]["intercept"]),
                "weights": {name: float(value) for name, value in zip(sb.FEATURES, models["ridge_7"]["weights"])},
                "means": {name: float(value) for name, value in zip(sb.FEATURES, models["ridge_7"]["means"])},
                "sds": {name: float(value) for name, value in zip(sb.FEATURES, models["ridge_7"]["sds"])},
                "lambda": models["ridge_7"]["lambda"],
            },
        },
    }


def evaluate_official(items: list[dict[str, Any]], ridge_lambda: float = 1.0,
                      bootstrap_reps: int = 2000, seed: int = 7) -> dict[str, Any]:
    train, test = official_split(items)
    return evaluate_models_on(train, test, ridge_lambda, bootstrap_reps, seed)


def select_calibration_model(validation_differences: dict[str, dict[str, float]]) -> dict[str, Any]:
    """Model selection on validation only; defaults to simpler affine when Ridge is not proven."""
    def negative_ci(key: str) -> bool:
        return validation_differences[key]["ci_high"] < 0.0

    def positive_ci(key: str) -> bool:
        return validation_differences[key]["ci_low"] > 0.0

    calibration_supported = (
        negative_ci("affine_minus_raw_mae") or negative_ci("ridge_minus_raw_mae")
    )
    ridge_beats_affine = (
        negative_ci("ridge_minus_affine_mae")
        and validation_differences["ridge_minus_affine_spearman"]["ci_low"] >= -0.01
    )
    affine_beats_ridge = positive_ci("ridge_minus_affine_mae")
    if not calibration_supported:
        selected = "raw"
    elif ridge_beats_affine:
        selected = "ridge_7"
    elif affine_beats_ridge or negative_ci("affine_minus_raw_mae"):
        selected = "affine"
    elif negative_ci("ridge_minus_raw_mae"):
        selected = "ridge_7"
    else:
        selected = "affine"
    return {
        "selected_model": selected,
        "calibration_supported": bool(calibration_supported),
        "ridge_over_affine_established": bool(ridge_beats_affine),
        "affine_over_ridge_established": bool(affine_beats_ridge),
        "rule": (
            "raw unless validation MAE CI beats raw; Ridge only if validation MAE CI beats "
            "affine with Spearman CI not below -0.01; otherwise prefer affine"
        ),
    }


def role_summary(items: list[dict[str, Any]]) -> dict[str, Any]:
    by_role: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for item in items:
        by_role[item["row"].get("role", "")].append(item)
    roles = {}
    speakers = {}
    for role in ("train", "validation", "test"):
        subset = by_role.get(role, [])
        speakers[role] = {item["row"]["speaker"] for item in subset}
        roles[role] = _split_stats(subset)
        roles[role]["score_distribution"] = {
            str(score): count
            for score, count in sorted(Counter(int(item["human"]) for item in subset).items())
        }
    overlaps = {}
    names = ("train", "validation", "test")
    for i, left in enumerate(names):
        for right in names[i + 1:]:
            overlaps[f"{left}_{right}"] = len(speakers[left] & speakers[right])
    return {"roles": roles, "speaker_overlap": overlaps}


def _artifact_for_model(models: dict[str, Any], model: str,
                        metadata: dict[str, Any] | None = None) -> dict[str, Any]:
    if model == "affine":
        return affine_artifact_from_models(models, metadata)
    return artifact_from_models(models, metadata)


def _knot_count_from_method(name: str) -> int:
    if name.startswith("ridge_piecewise_k"):
        return int(name.rsplit("k", 1)[1])
    return 0


SELECTION_RULE_PROVENANCE = {
    "pre_registered_before_results": False,
    "initial_rule": (
        "validation-only worst-band MAE with global MAE tie-break; selected "
        "ridge_piecewise_k7 on 200-row validation"
    ),
    "revised_rule": (
        "rank-sum aggregation of validation global MAE/Spearman/worst-band MAE and "
        "train-CV MAE/SD/Spearman/fold stability, monotone band means required; "
        "selected ridge_7"
    ),
    "note": (
        "The rank-sum rule was added after seeing validation and train-CV results; "
        "the Ridge-7 selection is exploratory/provisional, not confirmatory. Freeze "
        "the artifact before a one-shot confirmation on the unseen 2,000 test rows."
    ),
}


def _per_speaker_spearman_summary(items: list[dict[str, Any]],
                                  predictions: list[float]) -> dict[str, Any]:
    by_speaker: dict[str, list[tuple[float, float]]] = defaultdict(list)
    for item, prediction in zip(items, predictions):
        by_speaker[item["row"]["speaker"]].append((item["human"] * 10.0, float(prediction)))
    rhos = []
    for rows in by_speaker.values():
        if len(rows) >= 2:
            rhos.append(sb.spearman([row[0] for row in rows], [row[1] for row in rows]))
    if not rhos:
        return {"speakers": 0}
    arr = np.asarray(rhos, dtype=float)
    return {
        "speakers": len(arr),
        "mean": float(arr.mean()),
        "sd": float(arr.std(ddof=1)) if len(arr) > 1 else 0.0,
        "min": float(arr.min()),
        "p25": float(np.percentile(arr, 25)),
        "median": float(np.median(arr)),
        "p75": float(np.percentile(arr, 75)),
        "max": float(arr.max()),
    }


def _distribution_summary(items: list[dict[str, Any]]) -> dict[str, Any]:
    human = np.asarray([item["human"] for item in items], dtype=float)
    raw = np.asarray([item["raw_upstream"] for item in items], dtype=float)
    return {
        "n": len(items),
        "human_mean": float(human.mean()) if len(human) else 0.0,
        "human_sd": float(human.std()) if len(human) else 0.0,
        "raw_mean": float(raw.mean()) if len(raw) else 0.0,
        "raw_sd": float(raw.std()) if len(raw) else 0.0,
        "score_counts": {
            str(score): int(count)
            for score, count in sorted(Counter(int(value) for value in human).items())
        },
    }


def run_manifest_benchmark(args: argparse.Namespace) -> int:
    data = sb.load_benchmark_items(
        Path(args.cache),
        include_words=False,
        manifest_path=Path(args.manifest),
        engine_lock_path=Path(args.engine_lock),
        fill_cache_flag=args.fill_cache,
        endpoint=args.endpoint,
        workers=args.workers,
        timeout=args.cache_timeout,
        progress_every=args.progress_every,
    )
    items = enrich_items(data["items"])
    roles: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for item in items:
        roles[item["row"].get("role")].append(item)
    train = roles.get("train", [])
    validation = roles.get("validation", [])
    old_test = roles.get("test", [])
    if not train or not validation:
        raise SystemExit("manifest must define non-empty train and validation roles")
    role_stats = role_summary(items)
    if any(value != 0 for key, value in role_stats["speaker_overlap"].items()
           if "train_validation" in key):
        raise SystemExit(f"train/validation speaker overlap: {role_stats['speaker_overlap']}")

    knot_counts = PIECEWISE_KNOT_COUNTS
    cv_study = cross_validate_methods(
        train,
        k=args.cv_folds,
        repeats=args.cv_repeats,
        seed=args.seed,
        ridge_lambda=args.ridge_lambda,
        knot_counts=knot_counts,
        inner_folds=args.cv_folds,
    )
    validation_results = evaluate_validation_methods(
        train,
        validation,
        cv_folds=args.cv_folds,
        seed=args.seed,
        ridge_lambda=args.ridge_lambda,
        knot_counts=knot_counts,
    )
    selection = select_validation_method(validation_results, cv_study=cv_study)
    selected_method = selection["selected_method"]

    combined = train + validation
    final_models = fit_models(combined, args.ridge_lambda)
    final_artifact: dict[str, Any] | None = None
    expected_knots: list[dict[str, float]] | None = None
    knot_count_selected = _knot_count_from_method(selected_method)
    if selected_method == "affine":
        final_artifact = affine_artifact_from_models(final_models)
    elif selected_method == "ridge_7":
        final_artifact = artifact_from_models(final_models)
    elif selected_method.startswith("ridge_piecewise_k"):
        combined_oof = oof_ridge_ratings(
            combined, args.cv_folds, args.seed, args.ridge_lambda
        )
        learned_knots = fit_piecewise_knots(
            combined_oof, [item["human"] for item in combined], knot_count_selected
        )
        final_artifact = artifact_from_models(final_models)
        final_artifact["model"] = "ridge_7_piecewise"
        final_artifact["knots"] = learned_knots
        final_artifact["post_calibration"] = {
            "type": "monotone_piecewise_linear",
            "knot_count": knot_count_selected,
            "fit": "out_of_fold_combined_train_validation",
        }
        expected_knots = learned_knots
    elif selected_method != "raw":
        raise SystemExit(f"unsupported selected method: {selected_method}")

    def predict_final(target_items: list[dict[str, Any]]) -> list[float]:
        if final_artifact is None:
            return [float(item["raw_upstream"]) for item in target_items]
        return predict_with_artifact(final_artifact, target_items)

    old_test_reference = None
    if old_test:
        old_test_reference = {
            "note": "500 previously seen test utterances; reference only, NOT used for selection",
            "selected": evaluate_predictions(old_test, predict_final(old_test)),
            "raw": evaluate_predictions(old_test, [item["raw_upstream"] for item in old_test]),
        }

    raw_validation_mae = validation_results["raw"]["metrics"]["global"]["mae"]
    selected_validation_metrics = validation_results[selected_method]["metrics"]
    calibration_supported = bool(
        selected_method != "raw"
        and selected_validation_metrics["global"]["mae"] < raw_validation_mae
    )
    decision = {
        "selected_method": selected_method,
        "calibration_supported": calibration_supported,
        "validation_selected_mae": selected_validation_metrics["global"]["mae"],
        "validation_raw_mae": raw_validation_mae,
        "selection_rule": selection["rule"],
    }

    artifact_check = None
    if final_artifact is not None:
        check_path = Path(args.write_calibration) if args.write_calibration else Path(args.artifact)
        expected_model = (
            "ridge_7_piecewise" if selected_method.startswith("ridge_piecewise")
            else selected_method
        )
        if check_path.exists():
            artifact_check = artifact_report(
                check_path, final_models, old_test or validation,
                expected_model=expected_model, expected_knots=expected_knots,
            )

    if args.write_calibration:
        if final_artifact is None:
            raise SystemExit("selected model is raw; no calibration artifact to write")
        if not calibration_write_allowed(decision, args.force_write_calibration):
            raise SystemExit("refusing to write calibration: validation evidence does not support calibration")
        metadata = {
            "dataset": "mispeech/speechocean762",
            "dataset_revision": sb.DATASET_REVISION,
            "model": selected_method,
            "selected_on": "validation_200",
            "selection_rule": selection["rule"],
            "selection_rule_provenance": SELECTION_RULE_PROVENANCE,
            "knot_count": knot_count_selected or None,
            "knots_source": (
                "out-of-fold Ridge ratings on combined train+validation after method selection"
                if knot_count_selected else "identity 0..10 -> 0..100"
            ),
            "fit_rows": len(combined),
            "fit_speakers": len({item["row"]["speaker"] for item in combined}),
            "train_rows": len(train),
            "validation_rows": len(validation),
            "manifest": sb.display_path(Path(args.manifest)),
            "manifest_sha256": sb.sha256_file(Path(args.manifest)),
            "manifest_sampling": data["manifest"].get("sampling"),
            "engine": {
                "fingerprint": data["engine_fingerprint"],
                "fingerprint_hash": data["engine_hash"],
            },
            "cache": sb.display_path(Path(args.cache)),
            "cache_sha256": sb.sha256_file(Path(args.cache)),
            "ridge_lambda": args.ridge_lambda,
            "validation_selected_metrics": selected_validation_metrics,
            "old_test_reference_only": old_test_reference,
            "script": "scripts/benchmark_pronounce.py",
        }
        final_artifact["provenance"] = metadata
        write_report(Path(args.write_calibration), final_artifact)
        artifact_check = artifact_report(
            Path(args.write_calibration), final_models, old_test or validation,
            expected_model=("ridge_7_piecewise" if selected_method.startswith("ridge_piecewise") else selected_method),
            expected_knots=expected_knots,
        )
        print(f"wrote calibration artifact: {args.write_calibration}")

    validation_report = {
        name: {
            "metrics": entry["metrics"],
            **({"knots": entry["knots"]} if "knots" in entry else {}),
        }
        for name, entry in validation_results.items()
    }
    artifact_snapshot = None
    if final_artifact is not None:
        artifact_snapshot = {
            key: value for key, value in final_artifact.items() if key != "provenance"
        }
    diagnostics = {
        "selection_rule_provenance": SELECTION_RULE_PROVENANCE,
        "coefficient_stability_train_repeated_splits": repeated_speaker_splits(
            train, repeats=100, seed=args.seed, ridge_lambda=args.ridge_lambda
        )["coefficient_stability"],
        "per_speaker_spearman": {
            "validation_selected_heldout_from_train_fit": _per_speaker_spearman_summary(
                validation, validation_results[selected_method]["predictions"]
            ),
            "old_test_selected_reference_only": _per_speaker_spearman_summary(
                old_test, predict_final(old_test)
            ) if old_test else {"speakers": 0},
        },
        "distribution_summary": {
            "train": _distribution_summary(train),
            "validation": _distribution_summary(validation),
            "old_test_reference_only": _distribution_summary(old_test) if old_test else None,
        },
    }
    report = {
        "benchmark": "calibration-methods-study",
        "dataset": {
            "name": "mispeech/speechocean762",
            "revision": sb.DATASET_REVISION,
            "cache": sb.display_path(Path(args.cache)),
            "cache_sha256": sb.sha256_file(Path(args.cache)),
            "cache_stats": data["cache_stats"],
            "cache_locked": data["cache_locked"],
            "fill_cache": data["fill_cache"],
            "engine_fingerprint": data["engine_fingerprint"],
            "engine_hash": data["engine_hash"],
            "manifest": sb.display_path(Path(args.manifest)),
            "manifest_sha256": sb.sha256_file(Path(args.manifest)),
            "manifest_sampling": data["manifest"].get("sampling"),
        },
        "config": {
            "ridge_lambda": args.ridge_lambda,
            "cv_folds": args.cv_folds,
            "cv_repeats": args.cv_repeats,
            "seed": args.seed,
            "knot_counts": list(knot_counts),
        },
        "protocol": {
            "train_rows": len(train),
            "validation_rows": len(validation),
            "old_test_rows": len(old_test),
            "old_test_used_for_selection": False,
            "selection_split": "validation",
            "selection_rule_pre_registered": False,
            "selection_rule_provenance": SELECTION_RULE_PROVENANCE,
            "piecewise_knot_source": "out-of-fold predictions only (inner folds during CV; grouped OOF on train for validation)",
            "external_2000_test_opened": False,
        },
        "roles": role_stats,
        "diagnostics": diagnostics,
        "duration_coverage": {
            role: duration_coverage(rows)
            for role, rows in (("train", train), ("validation", validation), ("test", old_test))
            if rows
        },
        "train_cv": cv_study,
        "validation": validation_report,
        "selection": selection,
        "decision": decision,
        "final_artifact_snapshot": artifact_snapshot,
        "artifact_check": artifact_check,
        "old_test_reference_only": old_test_reference,
    }

    print("Calibration methods study — 500 train / 200 validation; old 500 test reference only")
    print(f"engine hash: {data['engine_hash']}")
    print("\nTrain grouped CV (pooled OOF, mean±sd across repeats):")
    print("  method                 MAE               Spearman          fold-MAE sd")
    for method, entry in cv_study["methods"].items():
        oof = entry["pooled_oof"]
        fold = entry["fold_stability"]
        print(f"  {method:22s} {oof['mae']['mean']:6.3f}±{oof['mae']['sd']:.3f}  "
              f"{oof['spearman']['mean']:.4f}±{oof['spearman']['sd']:.4f}  "
              f"{fold['mae']['sd']:.3f}")
    print("\nTrain CV bucket MAE / bias (selected method and baselines):")
    for method in ("raw", "affine", "ridge_7", selected_method):
        if method not in cv_study["methods"]:
            continue
        bands_text = []
        for key, value in cv_study["methods"][method]["pooled_oof"]["bands"].items():
            if value.get("n"):
                bands_text.append(
                    f"{key}:MAE {value['mae']['mean']:.1f} bias {value['bias']['mean']:+.1f}"
                )
        print(f"  {method:22s} " + " | ".join(bands_text))
    print("\nValidation ranking (selection split):")
    for row in selection["ranking"]:
        print(f"  {row['method']:22s} MAE={row['global_mae']:.3f} rho={row['global_spearman']:.4f} "
              f"maxBandMAE={row['max_band_mae']:.2f} monotone={row['band_mean_monotonic']} "
              f"complexity={row['complexity']} knots={row['knots']}")
    print(f"\nSelected method: {selected_method}")
    if old_test_reference:
        print("Old 500 test (reference only, NOT used for selection):")
        for name in ("raw", "selected"):
            m = old_test_reference[name]["global"]
            print(f"  {name:8s} MAE={m['mae']:.3f} rho={m['spearman']:.4f}")
        bands_text = []
        for key, value in old_test_reference["selected"]["bands"].items():
            if value.get("n"):
                bands_text.append(
                    f"{key}:MAE {value['mae']:.1f} bias {value['bias']:+.1f}"
                )
        print("  selected bands: " + " | ".join(bands_text))
    if artifact_check:
        print("Artifact check:", json.dumps({
            "path": artifact_check["path"],
            "kind": artifact_check.get("kind"),
            "matches_selected_model": artifact_check.get("matches_selected_model"),
            "matches_official_train_refit": artifact_check.get("matches_official_train_refit"),
        }))
    if args.report:
        write_report(Path(args.report), report)
        print(f"wrote report: {args.report}")
    return 0

def decision_summary(differences: dict[str, dict[str, float]]) -> dict[str, Any]:
    def clearly_negative(key: str) -> bool:
        return differences[key]["ci_high"] < 0.0

    def clearly_positive(key: str) -> bool:
        return differences[key]["ci_low"] > 0.0

    calibration_supported = clearly_negative("affine_minus_raw_mae") or clearly_negative("ridge_minus_raw_mae")
    ridge_over_affine = (
        clearly_negative("ridge_minus_affine_mae")
        and differences["ridge_minus_affine_spearman"]["ci_low"] >= -0.01
    )
    affine_over_ridge = clearly_positive("ridge_minus_affine_mae")
    if not calibration_supported:
        recommendation = "raw"
    elif ridge_over_affine:
        recommendation = "ridge_7"
    elif affine_over_ridge:
        recommendation = "affine"
    else:
        recommendation = "no_proven_winner_between_affine_and_ridge_7"
    return {
        "calibration_supported": calibration_supported,
        "ridge_over_affine_established": ridge_over_affine,
        "affine_over_ridge_established": affine_over_ridge,
        "ridge_minus_affine_mae_mean": float(differences["ridge_minus_affine_mae"]["mean"]),
        "point_estimate_preference": (
            "ridge_7" if differences["ridge_minus_affine_mae"]["mean"] < 0
            else "affine" if differences["ridge_minus_affine_mae"]["mean"] > 0
            else "tie"
        ),
        "recommendation": recommendation,
    }


def calibration_write_allowed(decision: dict[str, Any], force: bool = False) -> bool:
    return bool(force or decision.get("calibration_supported"))


def write_report(path: Path, report: dict[str, Any]) -> None:
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")


def _print_table(title: str, section: dict[str, Any]) -> None:
    print(f"\n{title}")
    print("  model        Spearman   MAE(0-100)")
    for name in ("raw", "affine", "ridge_7"):
        if name in section:
            print(f"  {name:12s} {section[name]['spearman']:8.4f}   {section[name]['mae']:8.3f}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cache", type=Path, default=None)
    parser.add_argument("--manifest", type=Path, default=None,
                        help="three-way speaker-disjoint manifest (train/validation/test)")
    parser.add_argument("--engine-lock", type=Path, default=sb.ENGINE_LOCK_PATH)
    parser.add_argument("--report", type=Path, default=None)
    parser.add_argument("--artifact", type=Path, default=CALIBRATION)
    parser.add_argument("--write-calibration", type=Path, default=None)
    parser.add_argument("--force-write-calibration", action="store_true")
    parser.add_argument("--fill-cache", action="store_true",
                        help="score the frozen sample through --endpoint when cache entries are missing")
    parser.add_argument("--endpoint", default=os.environ.get("PRONOUNCE_SERVICE_URL", "http://127.0.0.1:8001"))
    parser.add_argument("--cache-timeout", type=int, default=120)
    parser.add_argument("--workers", type=int, default=2)
    parser.add_argument("--progress-every", type=int, default=25)
    parser.add_argument("--engine-version", default="openpronounce-v0.3.1-kokoro")
    parser.add_argument("--ridge-lambda", type=float, default=1.0)
    parser.add_argument("--cv-folds", type=int, default=5)
    parser.add_argument("--cv-repeats", type=int, default=5)
    parser.add_argument("--split-repeats", type=int, default=100)
    parser.add_argument("--bootstrap-reps", type=int, default=2000)
    parser.add_argument("--seed", type=int, default=7)
    args = parser.parse_args()
    if args.cache is None:
        args.cache = sb.DEFAULT_ENGINE_CACHE if args.manifest else sb.DEFAULT_CACHE
    if args.manifest is not None:
        return run_manifest_benchmark(args)

    parity_check()
    rows = sb.load_rows(include_words=False)
    full_summary = split_summary(
        [{"row": {"split": row["split"], "speaker": row["speaker"], "text": row["text"]}} for row in rows]
    )
    selected_rows = sb.select_legacy_sample(rows)
    fill_stats = None
    if args.fill_cache:
        existing = sb.load_cache(args.cache) if args.cache.exists() else {}
        existing, fill_stats = sb.fill_cache(
            args.endpoint, selected_rows, args.cache, existing, timeout=args.cache_timeout
        )
    if not args.cache.exists():
        raise SystemExit(
            f"response cache missing: {args.cache}; pass --fill-cache with a running pronounce endpoint"
        )
    cache = sb.load_cache(args.cache)
    matched_all, cache_stats = sb.match_cache(rows, cache)
    selected_keys = {row["key"] for row in selected_rows}
    matched = [item for item in matched_all if item["key"] in selected_keys]
    cache_stats["selected_sample_rows"] = len(selected_keys)
    cache_stats["matched_outside_sample"] = len(matched_all) - len(matched)
    if not matched:
        raise SystemExit(f"no cached responses matched the frozen sample in {args.cache}")
    items = enrich_items(matched)
    summary = split_summary(items)
    if summary["speaker_overlap"] != 0:
        raise SystemExit("official split has speaker overlap; refusing to benchmark")
    train, test = official_split(items)
    if not train or not test:
        raise SystemExit("official train/test split is empty; refusing to benchmark")

    official = evaluate_official(items, ridge_lambda=args.ridge_lambda,
                                 bootstrap_reps=args.bootstrap_reps, seed=args.seed)
    cv = cross_validate_within_train(train, k=args.cv_folds, repeats=args.cv_repeats,
                                     seed=args.seed, ridge_lambda=args.ridge_lambda)
    repeated = repeated_speaker_splits(train, repeats=args.split_repeats,
                                       seed=args.seed, ridge_lambda=args.ridge_lambda)
    models = fit_models(train, args.ridge_lambda)
    artifact = artifact_report(args.artifact, models, test)
    decision = decision_summary(official["bootstrap"]["differences"])

    sample_selection = {
        "method": "legacy_short_utterance_stratified",
        "max_words": sb.LEGACY_SAMPLE_MAX_WORDS,
        "limit": sb.LEGACY_SAMPLE_LIMIT,
        "seed": sb.LEGACY_SAMPLE_SEED,
        "selected_rows": len(selected_rows),
        "selected_keys": len(selected_keys),
        "exact_key_match": {item["key"] for item in matched} == selected_keys,
    }
    report = {
        "benchmark": "pronounce-calibration",
        "dataset": {
            "name": "mispeech/speechocean762",
            "revision": sb.DATASET_REVISION,
            "cache": sb.display_path(args.cache),
            "cache_sha256": sb.sha256_file(args.cache) if args.cache.exists() else None,
            "cache_stats": cache_stats,
            "full_dataset": full_summary,
            "sample_selection": sample_selection,
            "engine_version": args.engine_version,
            "fill_cache": fill_stats,
        },
        "config": {
            "ridge_lambda": args.ridge_lambda,
            "cv_folds": args.cv_folds,
            "cv_repeats": args.cv_repeats,
            "split_repeats": args.split_repeats,
            "bootstrap_reps": args.bootstrap_reps,
            "seed": args.seed,
        },
        "split": summary,
        "official": official,
        "grouped_cv": cv,
        "repeated_speaker_splits": repeated,
        "artifact": artifact,
        "decision": decision,
    }

    print("Pronunciation calibration benchmark")
    print(f"matched rows: {len(items)} ({summary['train']['rows']} official train / "
          f"{summary['test']['rows']} official test)")
    print(f"speakers: train={summary['train']['speakers']} test={summary['test']['speakers']} "
          f"overlap={summary['speaker_overlap']} text_overlap={summary['text_overlap']}")
    _print_table("Official train -> locked official test", official["models"])
    print("\nOfficial-test paired bootstrap differences (95% CI):")
    for key in ("affine_minus_raw_mae", "ridge_minus_raw_mae", "ridge_minus_affine_mae",
                "ridge_minus_affine_spearman"):
        entry = official["bootstrap"]["differences"][key]
        print(f"  {key:34s} {entry['mean']:+.4f}  [{entry['ci_low']:+.4f}, {entry['ci_high']:+.4f}]")
    print("\nValidation (voice-speaker grouped CV inside official train):")
    for name in ("raw", "affine", "ridge_7"):
        row = cv["models"][name]
        print(f"  {name:8s} Spearman={row['spearman']['mean']:.4f}±{row['spearman']['sd']:.4f} "
              f"MAE={row['mae']['mean']:.3f}±{row['mae']['sd']:.3f}")
    print("\nRepeated speaker-disjoint splits inside official train:")
    for name in ("raw", "affine", "ridge_7"):
        row = repeated["models"][name]
        print(f"  {name:8s} Spearman={row['spearman']['mean']:.4f}±{row['spearman']['sd']:.4f} "
              f"MAE={row['mae']['mean']:.3f}±{row['mae']['sd']:.3f}")
    print("\nRidge coefficient stability (standardized):")
    for name in sb.FEATURES:
        cv_row = cv["coefficient_stability"][name]
        split_row = repeated["coefficient_stability"][name]
        print(f"  {name:20s} CV mean={cv_row['mean']:+.3f} sd={cv_row['sd']:.3f} "
              f"positive={cv_row['positive_rate'] * 100:3.0f}% | "
              f"splits positive={split_row['positive_rate'] * 100:3.0f}% "
              f"(sd={split_row['sd']:.3f})")
    print("\nArtifact check:")
    print(f"  path={artifact['path']} exists={artifact['exists']} "
          f"matches_official_train_refit={artifact['matches_official_train_refit']}")
    if artifact.get("exists"):
        print(f"  max parameter delta={artifact['parameter_delta']['max_abs_delta']:.6f} "
              f"({artifact['parameter_delta']['max_field']})")
        if artifact.get("official_test_metrics"):
            m = artifact["official_test_metrics"]
            print(f"  artifact official-test Spearman={m['spearman']:.4f} MAE={m['mae']:.3f}")
    print("\nDecision:", json.dumps(decision, ensure_ascii=False))

    if args.report:
        write_report(args.report, report)
        print(f"\nwrote report: {args.report}")

    if args.write_calibration:
        if not calibration_write_allowed(decision, args.force_write_calibration):
            raise SystemExit(
                "refusing to write calibration: calibration_supported is false "
                "(pass --force-write-calibration to override explicitly)"
            )
        metadata = {
            "dataset": "mispeech/speechocean762",
            "dataset_revision": sb.DATASET_REVISION,
            "trained_split": "official-train",
            "train_rows": summary["train"]["rows"],
            "train_speakers": summary["train"]["speakers"],
            "full_dataset": {
                "rows": full_summary["total_rows"],
                "train": full_summary["train"],
                "test": full_summary["test"],
            },
            "sample_selection": sample_selection,
            "engine_version": args.engine_version,
            "cache": sb.display_path(args.cache),
            "cache_sha256": sb.sha256_file(args.cache) if args.cache.exists() else None,
            "ridge_lambda": args.ridge_lambda,
            "script": "scripts/benchmark_pronounce.py",
        }
        baseline_artifact = artifact_from_models(models)
        metadata["official_test_metrics"] = metrics_for_predictions(
            test, predict_with_artifact(baseline_artifact, test)
        )
        generated = artifact_from_models(models, metadata=metadata)
        write_report(args.write_calibration, generated)
        print(f"wrote calibration artifact: {args.write_calibration}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
