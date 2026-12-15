#!/usr/bin/env python3
"""Single-word validation for the word-game pass threshold (spec §5.3).

For the first 10 world-1 chapters it scores, through the pronounce container's
/pronunciation endpoint, (a) a Kokoro-clean clip of the target, (b) a wrong-word
clip (another chapter's clean clip sent with this target's expected text),
(c) silence, and (d) optional human mispronounced WAVs from
--mispronounced-dir named <ord>-*.wav. Exits non-zero unless clean pass rate
>= 80% and wrong-word/silence pass rate <= 10% at threshold 60.

Scores are the production calibrated score (same feature extraction and
calibration.json as internal/voice/pronounce_map.go), not the container's raw
"score" field.
"""
from __future__ import annotations

import argparse
import json
import math
import os
import subprocess
import sys
import tempfile
import wave
from pathlib import Path

import requests

sys.path.insert(0, str(Path(__file__).resolve().parent))
from generate_word_game_audio import (  # noqa: E402
    MODEL_PATH,
    VOICES_PATH,
    _load_dotenv,
    preflight,
    synthesize,
)

THRESHOLD = 60.0
CALIBRATION_PATH = (
    Path(__file__).resolve().parent.parent
    / "internal"
    / "voice"
    / "calibration"
    / "calibration.json"
)
FEATURE_ORDER = [
    "phoneErrorRate",
    "wordErrorRate",
    "flaggedShare",
    "editMean",
    "meanWrongConfidence",
    "acousticNorm",
    "logLength",
]


def load_calibration() -> dict:
    return json.loads(CALIBRATION_PATH.read_text(encoding="utf-8"))


def extract_features(resp: dict) -> dict[str, float]:
    """Mirror internal/voice/pronounce_map.go ExtractFeatures."""
    diff = resp.get("differences") or {}
    expected_phones = diff.get("expected_phones") or []
    words_with_errors = diff.get("words_with_errors") or []
    errors = diff.get("errors") or []
    words = len(expected_phones)
    flagged = len(words_with_errors)

    distances = {
        int(entry.get("position", 0)): float(entry.get("phone_distance") or 0)
        for entry in errors
    }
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
        "meanWrongConfidence": (sum(confidences) / len(confidences))
        if confidences
        else 0.0,
        "acousticNorm": (float(resp.get("acoustic_distance") or 0) / words)
        if words
        else 0.0,
        "logLength": math.log(learner_ms / reference_ms)
        if reference_ms > 0 and learner_ms > 0
        else 0.0,
    }


def calibrated_score(resp: dict, calibration: dict) -> float:
    """Mirror calibration.Calibration.Score + pronounce_map degeneracy floor."""
    diff = resp.get("differences") or {}
    expected_phones = diff.get("expected_phones") or []
    per = float(diff.get("phoneme_error_rate") or 0)
    wer = float(diff.get("word_error_rate") or 0)
    if not expected_phones or per >= 1 or wer >= 1:
        return 0.0
    features = extract_features(resp)
    log_known = (
        (resp.get("reference_duration_ms") or 0) > 0
        and (resp.get("learner_duration_ms") or 0) > 0
    )
    rating = float(calibration["intercept"])
    for name in FEATURE_ORDER:
        if name == "logLength" and not log_known:
            continue
        sd = float(calibration["sds"].get(name, 0) or 0)
        z = 0.0
        if sd != 0:
            z = (features[name] - calibration["means"].get(name, 0)) / sd
        rating += float(calibration["weights"].get(name, 0)) * z
    knots = calibration["knots"]
    score = knots[-1]["score"]
    if rating <= knots[0]["rating"]:
        score = knots[0]["score"]
    else:
        for index in range(1, len(knots)):
            if rating <= knots[index]["rating"]:
                left, right = knots[index - 1], knots[index]
                span = right["rating"] - left["rating"]
                if span == 0:
                    score = right["score"]
                else:
                    t = (rating - left["rating"]) / span
                    score = left["score"] + t * (right["score"] - left["score"])
                break
    return math.floor(max(0.0, min(100.0, score)) * 100 + 0.5) / 100


def to_wav(mp3: Path, wav: Path) -> Path:
    subprocess.run(
        [
            "ffmpeg",
            "-loglevel",
            "error",
            "-y",
            "-i",
            str(mp3),
            "-ar",
            "16000",
            "-ac",
            "1",
            str(wav),
        ],
        check=True,
    )
    return wav


def silence_wav(path: Path, seconds: float = 0.8) -> Path:
    with wave.open(str(path), "wb") as out:
        out.setnchannels(1)
        out.setsampwidth(2)
        out.setframerate(16000)
        out.writeframes(b"\x00\x00" * int(16000 * seconds))
    return path


def score(endpoint: str, expected: str, wav: Path, calibration: dict) -> float | None:
    with wav.open("rb") as fh:
        response = requests.post(
            f"{endpoint.rstrip('/')}/pronunciation",
            files={"file": ("clip.wav", fh, "audio/wav")},
            data={"expected_text": expected, "lang": "en"},
            timeout=60,
        )
    if response.status_code >= 400:
        return None
    return calibrated_score(json.loads(response.text), calibration)


def fmt(value: float | None) -> str:
    return "error" if value is None else f"{value:.1f}"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Validate word-game scoring on single words."
    )
    parser.add_argument("--endpoint", default="http://127.0.0.1:8011")
    parser.add_argument("--mispronounced-dir", type=Path)
    args = parser.parse_args(argv)

    _load_dotenv()
    database_url = os.environ.get("DATABASE_URL")
    if not database_url:
        raise SystemExit("DATABASE_URL is required (apps/api/.env)")
    import psycopg

    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            cur.execute(
                "SELECT ord, text FROM word_game_chapters WHERE world = 1 ORDER BY ord LIMIT 10"
            )
            targets = cur.fetchall()
    calibration = load_calibration()
    preflight()
    from kokoro_onnx import Kokoro

    kokoro = Kokoro(str(MODEL_PATH), str(VOICES_PATH))
    with tempfile.TemporaryDirectory(prefix="word-game-validate-") as tmp:
        tmpdir = Path(tmp)
        clean: dict[int, Path] = {}
        for ord_, text in targets:
            clean[ord_] = to_wav(synthesize(kokoro, text, tmpdir), tmpdir / f"{ord_}.wav")
        silence = silence_wav(tmpdir / "silence.wav")

        rows = []
        for index, (ord_, text) in enumerate(targets):
            other_ord, _ = targets[(index + 1) % len(targets)]
            rows.append(
                {
                    "ord": ord_,
                    "text": text,
                    "clean": score(args.endpoint, text, clean[ord_], calibration),
                    "wrong": score(args.endpoint, text, clean[other_ord], calibration),
                    "silence": score(args.endpoint, text, silence, calibration),
                }
            )

        mispronounced_rates: list[bool] = []
        mis_rows = []
        if args.mispronounced_dir and args.mispronounced_dir.is_dir():
            for ord_, text in targets:
                for wav in sorted(args.mispronounced_dir.glob(f"{ord_}-*.wav")):
                    value = score(args.endpoint, text, wav, calibration)
                    mis_rows.append((ord_, text, wav.name, value))
                    if value is not None:
                        mispronounced_rates.append(value >= THRESHOLD)

        print("| order | word | clean | wrong word | silence |")
        print("|---|---|---|---|---|")
        for row in rows:
            print(
                f"| {row['ord']} | {row['text']} | {fmt(row['clean'])} | {fmt(row['wrong'])} | {fmt(row['silence'])} |"
            )
        if mis_rows:
            print()
            print("| order | word | file | score |")
            print("|---|---|---|---|")
            for ord_, text, name, value in mis_rows:
                print(f"| {ord_} | {text} | {name} | {fmt(value)} |")

        clean_pass = (
            sum(
                1
                for row in rows
                if row["clean"] is not None and row["clean"] >= THRESHOLD
            )
            / len(rows)
        )
        wrong_values = [row["wrong"] for row in rows] + [
            row["silence"] for row in rows
        ]
        wrong_pass = (
            sum(
                1
                for value in wrong_values
                if value is not None and value >= THRESHOLD
            )
            / len(wrong_values)
        )
        print()
        print(f"clean pass rate: {clean_pass:.0%} (need >=80%)")
        print(f"wrong-word/silence pass rate: {wrong_pass:.0%} (need <=10%)")
        if mispronounced_rates:
            print(
                f"mispronounced pass rate: {sum(mispronounced_rates) / len(mispronounced_rates):.0%} ({len(mispronounced_rates)} clips, informational)"
            )
        return 0 if clean_pass >= 0.8 and wrong_pass <= 0.1 else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
