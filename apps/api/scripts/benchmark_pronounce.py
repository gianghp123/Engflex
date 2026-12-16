#!/usr/bin/env python3
"""Benchmark the D11 pronunciation score model on speechocean762.

Downloads nothing at run time (parquet files are fetched once with
huggingface_hub); scores a stratified sample through the local pronounce
container, caches raw responses, extracts the same features as Go, fits a
ridge regression on a stratified train half, and evaluates on the held-out
half. Calibration is written ONLY on a double win (Spearman AND MAE) over the
current and upstream formulas.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import math
import os
import tempfile
import wave
from pathlib import Path

import numpy as np
import pyarrow.parquet as pq
import requests
from scipy.stats import spearmanr

FEATURES = [
    "phoneErrorRate",
    "wordErrorRate",
    "flaggedShare",
    "editMean",
    "meanWrongConfidence",
    "acousticNorm",
    "logLength",
]
HERE = Path(__file__).resolve().parent
DATASET_DIR = HERE / "data" / "speechocean762"
FIXTURE = HERE.parent / "internal" / "voice" / "tests" / "testdata" / "container_pronunciation.json"
CALIBRATION = HERE.parent / "internal" / "voice" / "calibration" / "calibration.json"
ACOUSTIC_GOOD = 6.0
ACOUSTIC_BAD = 15.0


def clip(value: float) -> float:
    return max(0.0, min(100.0, value))


def extract_features(resp: dict) -> dict[str, float]:
    diff = resp.get("differences") or {}
    expected_phones = diff.get("expected_phones") or []
    words_with_errors = diff.get("words_with_errors") or []
    errors = diff.get("errors") or []
    words = len(expected_phones)
    flagged = len(words_with_errors)

    distances = {int(entry.get("position", 0)): float(entry.get("phone_distance") or 0) for entry in errors}
    edits = []
    for index, phones in enumerate(expected_phones):
        denom = max(1, len(phones))
        edits.append(min(1.0, distances.get(index, 0) / denom))

    confidences = [
        float(phone.get("confidence", 0))
        for entry in errors
        for phone in (entry.get("phones") or [])
        if phone.get("expected") != phone.get("heard")
    ]
    reference_ms = resp.get("reference_duration_ms") or 0
    learner_ms = resp.get("learner_duration_ms") or 0
    return {
        "phoneErrorRate": float(diff.get("phoneme_error_rate") or 0),
        "wordErrorRate": float(diff.get("word_error_rate") or 0),
        "flaggedShare": (flagged / words) if words else 0.0,
        "editMean": (sum(edits) / words) if words else 0.0,
        "meanWrongConfidence": (sum(confidences) / len(confidences)) if confidences else 0.0,
        "acousticNorm": (float(resp.get("acoustic_distance") or 0) / words) if words else 0.0,
        "logLength": math.log(learner_ms / reference_ms) if reference_ms > 0 and learner_ms > 0 else 0.0,
    }


def parity_check() -> None:
    """The Python extractor must reproduce the Go fixture numbers exactly."""
    if not FIXTURE.exists():
        raise SystemExit(f"parity fixture missing: {FIXTURE}")
    resp = json.loads(FIXTURE.read_text())
    f = extract_features(resp)
    expected = {
        "phoneErrorRate": 1.125, "wordErrorRate": 1.4286, "flaggedShare": 1.0,
        "editMean": 1.0, "meanWrongConfidence": 0.942125, "acousticNorm": 16.55 / 7, "logLength": 0.0,
    }
    for key, value in expected.items():
        assert abs(f[key] - value) < 1e-9, (key, f[key], value)
    print("parity: Python features match the Go fixture")


DATASET_REVISION = "06385584fad212b26134c656fdd3ccf9f093f33e"


def download_dataset() -> None:
    """Fetch the pinned parquet files once (imports huggingface_hub lazily)."""
    from huggingface_hub import hf_hub_download

    DATASET_DIR.mkdir(parents=True, exist_ok=True)
    for name in ("train-00000-of-00001.parquet", "test-00000-of-00001.parquet"):
        source = hf_hub_download(
            "mispeech/speechocean762", f"data/{name}",
            repo_type="dataset", revision=DATASET_REVISION,
        )
        target = DATASET_DIR / name
        if not target.exists():
            target.write_bytes(Path(source).read_bytes())


def load_rows(max_words: int) -> list[dict]:
    if not (DATASET_DIR / "train-00000-of-00001.parquet").exists():
        download_dataset()
    rows = []
    for name in ("train-00000-of-00001.parquet", "test-00000-of-00001.parquet"):
        path = DATASET_DIR / name
        if not path.exists():
            raise SystemExit(f"missing {path}; download the mispeech/speechocean762 parquet files first")
        table = pq.read_table(path)
        for index, row in enumerate(table.to_pylist()):
            audio = row.get("audio") or {}
            data = audio.get("bytes")
            if not data or not row.get("text"):
                continue
            if len(row["text"].split()) > max_words:
                continue
            # Very long files (usually trailing silence) can wedge the CPU
            # scorer; the benchmark needs short utterances anyway.
            if len(data) > 300_000:
                continue
            rows.append({
                "id": f"{name}:{index}",
                "text": row["text"],
                "score": float(row.get("total") or 0),
                "audio": data,
            })
    return rows


def stratified(rows: list[dict], limit: int, seed: int) -> list[dict]:
    rng = np.random.default_rng(seed)
    groups: dict[int, list[dict]] = {}
    for row in rows:
        groups.setdefault(int(row["score"]), []).append(row)
    for group in groups.values():
        rng.shuffle(group)
    picked = []
    scores = sorted(groups)
    per = max(1, limit // len(scores))
    for score in scores:
        picked.extend(groups[score][:per])
    rng.shuffle(picked)
    return picked[:limit]


def write_wav(data: bytes, path: Path) -> None:
    # The parquet audio is already 16 kHz mono WAV; passthrough keeps it exact.
    if data[:4] == b"RIFF":
        path.write_bytes(data)
        return
    with wave.open(str(path), "wb") as out:
        out.setnchannels(1)
        out.setsampwidth(2)
        out.setframerate(16000)
        out.writeframes(data)


def score(endpoint: str, row: dict, wav_path: Path) -> dict:
    with wav_path.open("rb") as fh:
        response = requests.post(
            f"{endpoint.rstrip('/')}/pronunciation",
            files={"file": ("utterance.wav", fh, "audio/wav")},
            data={"expected_text": row["text"], "lang": "en"},
            timeout=45,
        )
    response.raise_for_status()
    return response.json()


def baseline_current(f: dict[str, float]) -> float:
    return 0.6 * clip(100 * (1 - f["phoneErrorRate"])) + 0.4 * clip(100 * (1 - f["wordErrorRate"]))


def baseline_upstream(f: dict[str, float], resp: dict) -> float:
    acoustic = 100 * (1 - ((float(resp.get("acoustic_distance") or 0) - ACOUSTIC_GOOD) / (ACOUSTIC_BAD - ACOUSTIC_GOOD)))
    return (
        0.3 * clip(acoustic)
        + 0.4 * clip(100 * (1 - f["phoneErrorRate"]))
        + 0.3 * clip(100 * (1 - f["wordErrorRate"]))
    )


def baseline_per(f: dict[str, float]) -> float:
    return clip(100 * (1 - f["phoneErrorRate"]))


def fit_ridge(x: np.ndarray, y: np.ndarray, lam: float = 1.0) -> tuple[float, np.ndarray]:
    means = x.mean(axis=0)
    sds = x.std(axis=0)
    sds[sds == 0] = 1.0
    z = (x - means) / sds
    y_mean = y.mean()
    weights = np.linalg.solve(z.T @ z + lam * np.eye(z.shape[1]), z.T @ (y - y_mean))
    return float(y_mean), weights


def apply_ridge(f: dict[str, float], intercept: float, weights: np.ndarray,
                means: np.ndarray, sds: np.ndarray) -> float:
    vector = np.array([f[name] for name in FEATURES])
    z = (vector - means) / sds
    rating = intercept + float(z @ weights)
    return clip(rating * 10.0)


def stratified_split(rows: list[dict], seed: int) -> tuple[list[dict], list[dict]]:
    rng = np.random.default_rng(seed)
    groups: dict[int, list[dict]] = {}
    for item in rows:
        groups.setdefault(int(item["row"]["score"]), []).append(item)
    train, evaluation = [], []
    for group in groups.values():
        rng.shuffle(group)
        for index, row in enumerate(group):
            (train if index % 2 == 0 else evaluation).append(row)
    return train, evaluation


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--endpoint", default="http://127.0.0.1:8011")
    parser.add_argument("--limit", type=int, default=400)
    parser.add_argument("--max-words", type=int, default=6, help="skip long utterances (scoring cost)")
    parser.add_argument("--seed", type=int, default=762)
    parser.add_argument("--cache", type=Path, default=DATASET_DIR / "benchmark_cache.json")
    parser.add_argument("--calibration", type=Path, default=CALIBRATION)
    args = parser.parse_args()

    parity_check()
    rows = stratified(load_rows(args.max_words), args.limit, args.seed)
    print(f"sample: {len(rows)} utterances, score range {min(r['score'] for r in rows)}..{max(r['score'] for r in rows)}")

    cache: dict[str, dict] = {}
    if args.cache.exists():
        cache = json.loads(args.cache.read_text())
    responses: list[dict] = []
    with tempfile.TemporaryDirectory(prefix="speechocean-") as tmp:
        wav_path = Path(tmp) / "utterance.wav"
        for index, row in enumerate(rows, start=1):
            key = hashlib.sha256(row["audio"] + row["text"].encode()).hexdigest()
            if key not in cache:
                write_wav(row["audio"], wav_path)
                try:
                    cache[key] = score(args.endpoint, row, wav_path)
                except requests.RequestException as exc:
                    print(f"skip {row['id']}: {exc}", flush=True)
                    cache[key] = {"__error__": str(exc)}
                if index % 10 == 0:
                    args.cache.write_text(json.dumps(cache))
            if "__error__" in cache[key]:
                continue
            responses.append({"row": row, "resp": cache[key], "features": extract_features(cache[key])})
            if index % 25 == 0 or index == len(rows):
                print(f"scored {index}/{len(rows)}")
    args.cache.write_text(json.dumps(cache))

    train, evaluation = stratified_split(responses, args.seed)
    x = np.array([[item["features"][name] for name in FEATURES] for item in train])
    y = np.array([item["row"]["score"] for item in train])
    intercept, weights = fit_ridge(x, y)
    means = x.mean(axis=0)
    sds = x.std(axis=0)
    sds[sds == 0] = 1.0

    human = np.array([item["row"]["score"] for item in evaluation])
    predicted = np.array([apply_ridge(item["features"], intercept, weights, means, sds) for item in evaluation])
    current = np.array([baseline_current(item["features"]) for item in evaluation])
    upstream = np.array([baseline_upstream(item["features"], item["resp"]) for item in evaluation])
    per_only = np.array([baseline_per(item["features"]) for item in evaluation])

    def metrics(values: np.ndarray) -> tuple[float, float]:
        return float(spearmanr(human, values).statistic), float(np.mean(np.abs(human * 10 - values)))

    results = {
        "regression-v1": metrics(predicted),
        "current": metrics(current),
        "upstream": metrics(upstream),
        "per-only": metrics(per_only),
    }
    print("model                 spearman   MAE")
    for name, (rho, mae) in results.items():
        print(f"{name:20s} {rho:8.4f} {mae:8.3f}")
    print(f"train={len(train)} eval={len(evaluation)}")

    reg_rho, reg_mae = results["regression-v1"]
    win = (
        reg_rho > results["current"][0] and reg_rho > results["upstream"][0]
        and reg_mae < results["current"][1] and reg_mae < results["upstream"][1]
    )
    if not win:
        print("GATE FAILED: regression did not beat both current and upstream on Spearman AND MAE")
        return 1

    calibration = {
        "fitted": True,
        "intercept": intercept,
        "weights": {name: float(weight) for name, weight in zip(FEATURES, weights)},
        "means": {name: float(mean) for name, mean in zip(FEATURES, means)},
        "sds": {name: float(sd) for name, sd in zip(FEATURES, sds)},
        "knots": [{"rating": 0, "score": 0}, {"rating": 10, "score": 100}],
    }
    args.calibration.write_text(json.dumps(calibration, indent=2) + "\n")
    print(f"GATE PASSED; wrote {args.calibration}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
