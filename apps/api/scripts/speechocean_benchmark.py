"""Shared SpeechOcean762 benchmark helpers.

The benchmark keeps the official train/test split and speaker metadata from the
parquet files. Cached responses are matched back to rows by
``sha256(audio_bytes + text)`` — the legacy cache key — so existing caches remain
usable without re-scoring through the pronunciation container.
"""
from __future__ import annotations

import hashlib
import io
import json
import math
import wave
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path
from typing import Any, Callable, Iterable

import numpy as np

HERE = Path(__file__).resolve().parent
DATASET_DIR = HERE / "data" / "speechocean762"
TRAIN_FILE = "train-00000-of-00001.parquet"
TEST_FILE = "test-00000-of-00001.parquet"
DATASET_REVISION = "06385584fad212b26134c656fdd3ccf9f093f33e"
DEFAULT_CACHE = DATASET_DIR / "benchmark_cache_aligned_loglen.json"
DEFAULT_MANIFEST = HERE / "speechocean762_benchmark_manifest.json"
DEFAULT_ENGINE_CACHE = DATASET_DIR / "benchmark_cache_engine_locked_1200.json"
ENGINE_LOCK_PATH = HERE / "pronounce_engine_lock.json"

FEATURES = [
    "phoneErrorRate",
    "wordErrorRate",
    "flaggedShare",
    "editMean",
    "meanWrongConfidence",
    "acousticNorm",
    "logLength",
]

ACOUSTIC_GOOD = 6.0
ACOUSTIC_BAD = 15.0
LEGACY_SAMPLE_MAX_WORDS = 6
LEGACY_SAMPLE_LIMIT = 400
LEGACY_SAMPLE_SEED = 762
MAX_SAMPLE_AUDIO_BYTES = 300_000


def display_path(path: Path) -> str:
    resolved = Path(path).resolve()
    try:
        return str(resolved.relative_to(HERE.parent))
    except ValueError:
        return str(path)


def clip(value: float) -> float:
    return max(0.0, min(100.0, float(value)))


def cache_key(audio: bytes, text: str) -> str:
    return hashlib.sha256(audio + text.encode()).hexdigest()


def load_engine_lock(path: Path = ENGINE_LOCK_PATH) -> tuple[dict[str, Any], str]:
    fingerprint = json.loads(Path(path).read_text())
    canonical = json.dumps(fingerprint, sort_keys=True, separators=(",", ":")).encode()
    return fingerprint, hashlib.sha256(canonical).hexdigest()


def engine_cache_key(engine_hash: str, audio: bytes, text: str) -> str:
    """Cache key binds audio, text and the locked engine fingerprint digest."""
    return hashlib.sha256(engine_hash.encode() + b"\n" + audio + text.encode()).hexdigest()


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def download_dataset() -> None:
    """Fetch the pinned parquet files once (imports huggingface_hub lazily)."""
    from huggingface_hub import hf_hub_download

    DATASET_DIR.mkdir(parents=True, exist_ok=True)
    for name in (TRAIN_FILE, TEST_FILE):
        source = hf_hub_download(
            "mispeech/speechocean762",
            f"data/{name}",
            repo_type="dataset",
            revision=DATASET_REVISION,
        )
        target = DATASET_DIR / name
        if not target.exists():
            target.write_bytes(Path(source).read_bytes())


def load_rows(include_words: bool = False, engine_hash: str | None = None) -> list[dict[str, Any]]:
    """Load parquet metadata preserving official split, speaker and row ids."""
    try:
        import pyarrow.parquet as pq
    except ModuleNotFoundError as exc:  # pragma: no cover - operator hint
        raise SystemExit("missing pyarrow; run via `make benchmark-pronounce`") from exc

    if not (DATASET_DIR / TRAIN_FILE).exists() or not (DATASET_DIR / TEST_FILE).exists():
        download_dataset()

    columns = ["text", "total", "speaker", "audio"]
    if include_words:
        columns.append("words")
    rows: list[dict[str, Any]] = []
    for split, name in (("train", TRAIN_FILE), ("test", TEST_FILE)):
        table = pq.read_table(DATASET_DIR / name, columns=columns)
        for index in range(table.num_rows):
            record = {column: table[column][index].as_py() for column in columns}
            audio = record.pop("audio") or {}
            data = audio.get("bytes")
            if not data:
                continue
            text = record["text"] or ""
            row = {
                "id": f"{name}:{index}",
                "split": split,
                "index": index,
                "speaker": str(record["speaker"]),
                "text": text,
                "total": float(record["total"] or 0.0),
                "key": cache_key(data, text),
                "audio_len": len(data),
            }
            if engine_hash is not None:
                row["engine_key"] = engine_cache_key(engine_hash, data, text)
            if include_words:
                row["words"] = record.get("words") or []
            rows.append(row)
    return rows


def load_cache(path: Path) -> dict[str, dict[str, Any]]:
    return load_cache_document(path)[0]


def load_cache_document(path: Path) -> tuple[dict[str, dict[str, Any]], dict[str, Any] | None]:
    raw = json.loads(Path(path).read_text())
    if isinstance(raw, dict) and raw.get("schema") == 2 and isinstance(raw.get("responses"), dict):
        return raw["responses"], {
            "schema": 2,
            "engine": raw.get("engine") or {},
        }
    return raw, None


def write_cache_document(path: Path, responses: dict[str, dict[str, Any]],
                         engine_fingerprint: dict[str, Any], engine_hash: str) -> None:
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    document = {
        "schema": 2,
        "engine": {
            "fingerprint": engine_fingerprint,
            "fingerprint_hash": engine_hash,
        },
        "responses": responses,
    }
    path.write_text(json.dumps(document))


def match_cache(rows: list[dict[str, Any]], cache: dict[str, dict[str, Any]],
                key_field: str = "key") -> tuple[list[dict[str, Any]], dict[str, Any]]:
    """Attach cached responses to rows, preserving official metadata."""
    counts = Counter(row.get(key_field, "") for row in rows)
    duplicate_row_keys = sum(1 for key, count in counts.items() if key and count > 1)
    by_key: dict[str, dict[str, Any]] = {}
    for row in rows:
        key = row.get(key_field)
        if key and counts[key] == 1:
            by_key[key] = row
    items = []
    unmatched_cache_keys = 0
    error_cache_keys = 0
    for key, response in cache.items():
        if not isinstance(response, dict) or "__error__" in response:
            error_cache_keys += 1
            continue
        row = by_key.get(key)
        if row is None:
            unmatched_cache_keys += 1
            continue
        items.append({"key": key, "row": row, "resp": response})
    items.sort(key=lambda item: (item["row"]["split"], item["row"].get("id", item["key"])))
    stats = {
        "matched_rows": len(items),
        "unmatched_cache_keys": unmatched_cache_keys,
        "error_cache_keys": error_cache_keys,
        "duplicate_row_keys": duplicate_row_keys,
        "splits": dict(Counter(item["row"]["split"] for item in items)),
    }
    return items, stats


def _stratified_speakers(rows: list[dict[str, Any]], count: int) -> list[str]:
    by_speaker: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for row in rows:
        by_speaker[row["speaker"]].append(row)
    ranked = sorted(
        by_speaker,
        key=lambda speaker: (
            float(np.mean([row["total"] for row in by_speaker[speaker]])),
            speaker,
        ),
    )
    if count >= len(ranked):
        return ranked
    if count <= 1:
        return ranked[:count]
    picked: list[str] = []
    for index in range(count):
        position = int(round(index * (len(ranked) - 1) / (count - 1)))
        while ranked[position] in picked:
            position += 1
            if position >= len(ranked):
                position = 0
        picked.append(ranked[position])
    return picked


def build_three_way_manifest(rows: list[dict[str, Any]], train_speakers: int,
                             validation_speakers: int, test_speakers: int,
                             seed: int = 762) -> dict[str, Any]:
    """Deterministic speaker-stratified manifest over official SpeechOcean762 splits."""
    train_rows = [row for row in rows if row["split"] == "train"]
    test_rows = [row for row in rows if row["split"] == "test"]
    pool_speakers = _stratified_speakers(train_rows, train_speakers + validation_speakers)
    rng = np.random.default_rng(seed)
    shuffled = list(pool_speakers)
    rng.shuffle(shuffled)
    train_speaker_list = sorted(shuffled[:train_speakers])
    validation_speaker_list = sorted(shuffled[train_speakers:train_speakers + validation_speakers])
    test_speaker_list = sorted(_stratified_speakers(test_rows, test_speakers))
    selected = {
        "train": (train_rows, set(train_speaker_list)),
        "validation": (train_rows, set(validation_speaker_list)),
        "test": (test_rows, set(test_speaker_list)),
    }
    roles: dict[str, list[str]] = {}
    speakers: dict[str, list[str]] = {}
    for role, (candidate_rows, speaker_set) in selected.items():
        roles[role] = sorted(row["id"] for row in candidate_rows if row["speaker"] in speaker_set)
        speakers[role] = sorted(speaker_set)
    return {
        "schema": 1,
        "dataset": "mispeech/speechocean762",
        "dataset_revision": DATASET_REVISION,
        "sampling": {
            "method": "speaker_stratified_by_mean_score",
            "train_speakers": train_speakers,
            "validation_speakers": validation_speakers,
            "test_speakers": test_speakers,
            "seed": seed,
            "official_split_preserved": True,
        },
        "roles": roles,
        "speakers": speakers,
    }


def select_manifest_rows(rows: list[dict[str, Any]], manifest: dict[str, Any]) -> list[dict[str, Any]]:
    row_by_id = {row["id"]: row for row in rows}
    selected = []
    for role in ("train", "validation", "test"):
        for row_id in manifest["roles"].get(role, []):
            row = row_by_id.get(row_id)
            if row is None:
                continue
            copy = dict(row)
            copy["role"] = role
            selected.append(copy)
    selected.sort(key=lambda row: (row["role"], row["id"]))
    return selected


def select_legacy_sample(rows: list[dict[str, Any]], max_words: int = LEGACY_SAMPLE_MAX_WORDS,
                         limit: int = LEGACY_SAMPLE_LIMIT,
                         seed: int = LEGACY_SAMPLE_SEED) -> list[dict[str, Any]]:
    """Reproduce the frozen 278-row short-utterance sample deterministically."""
    eligible = [
        row for row in rows
        if len((row.get("text") or "").split()) <= max_words
        and int(row.get("audio_len") or 0) <= MAX_SAMPLE_AUDIO_BYTES
    ]
    rng = np.random.default_rng(seed)
    groups: dict[int, list[dict[str, Any]]] = {}
    for row in eligible:
        groups.setdefault(int(row["total"]), []).append(row)
    for group in groups.values():
        rng.shuffle(group)
    picked: list[dict[str, Any]] = []
    scores = sorted(groups)
    per = max(1, limit // len(scores)) if scores else 0
    for score in scores:
        picked.extend(groups[score][:per])
    rng.shuffle(picked)
    return picked[:limit]


def _wav_bytes(data: bytes) -> bytes:
    if data[:4] == b"RIFF":
        return data
    buffer = io.BytesIO()
    with wave.open(buffer, "wb") as out:
        out.setnchannels(1)
        out.setsampwidth(2)
        out.setframerate(16000)
        out.writeframes(data)
    return buffer.getvalue()


def fetch_audio_by_ids(row_ids: Iterable[str]) -> dict[str, bytes]:
    """Read audio bytes for selected row ids (`<parquet-file>:<index>`)."""
    try:
        import pyarrow.parquet as pq
    except ModuleNotFoundError as exc:  # pragma: no cover - operator hint
        raise SystemExit("missing pyarrow; run via `make benchmark-pronounce`") from exc
    wanted: dict[str, set[int]] = defaultdict(set)
    for row_id in row_ids:
        file_name, _, raw_index = row_id.rpartition(":")
        wanted[file_name].add(int(raw_index))
    out: dict[str, bytes] = {}
    for file_name, indices in wanted.items():
        table = pq.read_table(DATASET_DIR / file_name, columns=["audio"])
        for index in indices:
            audio = table["audio"][index].as_py() or {}
            data = audio.get("bytes")
            if data:
                out[f"{file_name}:{index}"] = data
    return out


def fill_cache(endpoint: str, rows: list[dict[str, Any]], cache_path: Path,
               cache: dict[str, Any] | None = None, timeout: int = 120) -> tuple[dict[str, Any], dict[str, int]]:
    """Optionally score selected rows missing from the local response cache."""
    cache = dict(cache or {})
    missing = [row for row in rows if row["key"] not in cache]
    if not missing:
        return cache, {"scored": 0, "errors": 0}
    import requests

    audio_by_id = fetch_audio_by_ids(row["id"] for row in missing)
    scored = errors = 0
    for offset, row in enumerate(missing, start=1):
        audio = audio_by_id.get(row["id"])
        if not audio:
            cache[row["key"]] = {"__error__": "missing audio"}
            errors += 1
        else:
            try:
                response = requests.post(
                    f"{endpoint.rstrip('/')}/pronunciation",
                    files={"file": ("utterance.wav", _wav_bytes(audio), "audio/wav")},
                    data={"expected_text": row["text"], "lang": "en"},
                    timeout=timeout,
                )
                response.raise_for_status()
                cache[row["key"]] = response.json()
                scored += 1
            except requests.RequestException as exc:
                cache[row["key"]] = {"__error__": str(exc)}
                errors += 1
        if offset % 10 == 0:
            cache_path.parent.mkdir(parents=True, exist_ok=True)
            cache_path.write_text(json.dumps(cache))
    cache_path.parent.mkdir(parents=True, exist_ok=True)
    cache_path.write_text(json.dumps(cache))
    return cache, {"scored": scored, "errors": errors}


def fill_v2_cache(endpoint: str, rows: list[dict[str, Any]], cache_path: Path,
                  engine_fingerprint: dict[str, Any], engine_hash: str,
                  workers: int = 2, timeout: int = 120,
                  progress_every: int = 25) -> tuple[dict[str, dict[str, Any]], dict[str, int]]:
    """Score sampled rows into a schema-v2 cache keyed by audio+text+engine hash."""
    responses: dict[str, dict[str, Any]] = {}
    if cache_path.exists():
        existing, metadata = load_cache_document(cache_path)
        if metadata is None:
            raise SystemExit(f"existing cache {cache_path} is legacy flat format; choose a new path")
        cached_hash = (metadata.get("engine") or {}).get("fingerprint_hash")
        if cached_hash != engine_hash:
            raise SystemExit(
                f"cache engine mismatch: file has {cached_hash}, lock has {engine_hash}; refusing to mix"
            )
        responses = dict(existing)
    missing = [
        row for row in rows
        if "engine_key" not in row
        or row["engine_key"] not in responses
        or "__error__" in responses[row["engine_key"]]
    ]
    if not missing:
        return responses, {"scored": 0, "errors": 0, "missing_before": 0}
    import requests

    audio_by_id = fetch_audio_by_ids(row["id"] for row in missing)

    def score_one(row: dict[str, Any]) -> tuple[str, dict[str, Any] | None, str | None]:
        audio = audio_by_id.get(row["id"])
        if not audio:
            return row["engine_key"], None, "missing audio"
        try:
            response = requests.post(
                f"{endpoint.rstrip('/')}/pronunciation",
                files={"file": ("utterance.wav", _wav_bytes(audio), "audio/wav")},
                data={"expected_text": row["text"], "lang": "en"},
                timeout=timeout,
            )
            response.raise_for_status()
            return row["engine_key"], response.json(), None
        except Exception as exc:  # noqa: BLE001 - capture per-row failure in cache
            return row["engine_key"], None, str(exc)

    scored = errors = completed = 0
    with ThreadPoolExecutor(max_workers=max(1, workers)) as executor:
        futures = [executor.submit(score_one, row) for row in missing]
        for future in as_completed(futures):
            key, response, error = future.result()
            if response is not None:
                responses[key] = response
                scored += 1
            else:
                responses[key] = {"__error__": error or "unknown error"}
                errors += 1
            completed += 1
            if completed % progress_every == 0:
                write_cache_document(cache_path, responses, engine_fingerprint, engine_hash)
    write_cache_document(cache_path, responses, engine_fingerprint, engine_hash)
    return responses, {"scored": scored, "errors": errors, "missing_before": len(missing)}


def load_benchmark_items(cache_path: Path, include_words: bool = False,
                         manifest_path: Path | None = None,
                         engine_lock_path: Path = ENGINE_LOCK_PATH,
                         fill_cache_flag: bool = False,
                         endpoint: str = "http://127.0.0.1:8001",
                         workers: int = 2, timeout: int = 180,
                         progress_every: int = 25) -> dict[str, Any]:
    """Load frozen benchmark items with engine lock + optional manifest roles."""
    fingerprint, engine_hash = load_engine_lock(engine_lock_path)
    cache_path = Path(cache_path)
    manifest = json.loads(Path(manifest_path).read_text()) if manifest_path else None
    if manifest is not None:
        rows = load_rows(include_words=include_words, engine_hash=engine_hash)
        selected = select_manifest_rows(rows, manifest)
        fill_stats = None
        if fill_cache_flag:
            _, fill_stats = fill_v2_cache(
                endpoint, selected, cache_path, fingerprint, engine_hash,
                workers=workers, timeout=timeout, progress_every=progress_every,
            )
        if not cache_path.exists():
            raise SystemExit(f"response cache missing: {cache_path}; pass --fill-cache")
        responses, metadata = load_cache_document(cache_path)
        if metadata is None:
            raise SystemExit(f"manifest benchmark requires schema-v2 engine-locked cache: {cache_path}")
        cache_hash = (metadata.get("engine") or {}).get("fingerprint_hash")
        if cache_hash != engine_hash:
            raise SystemExit(f"cache engine hash {cache_hash} != lock {engine_hash}; refusing to mix engines")
        items, cache_stats = match_cache(selected, responses, key_field="engine_key")
        missing = len(selected) - len(items)
        if missing:
            raise SystemExit(
                f"{missing} manifest rows missing/error in cache; rerun with --fill-cache"
            )
        return {
            "items": items,
            "manifest": manifest,
            "cache_stats": cache_stats,
            "cache_metadata": metadata,
            "cache_locked": True,
            "engine_fingerprint": fingerprint,
            "engine_hash": engine_hash,
            "fill_cache": fill_stats,
        }
    if not cache_path.exists():
        raise SystemExit(f"response cache missing: {cache_path}")
    responses, metadata = load_cache_document(cache_path)
    rows = load_rows(include_words=include_words)
    key_field = "engine_key" if metadata is not None else "key"
    if metadata is not None:
        cache_hash = (metadata.get("engine") or {}).get("fingerprint_hash")
        if cache_hash != engine_hash:
            raise SystemExit(f"cache engine hash {cache_hash} != lock {engine_hash}; refusing to mix engines")
        rows = load_rows(include_words=include_words, engine_hash=engine_hash)
    items, cache_stats = match_cache(rows, responses, key_field=key_field)
    return {
        "items": items,
        "manifest": None,
        "cache_stats": cache_stats,
        "cache_metadata": metadata,
        "cache_locked": metadata is not None,
        "engine_fingerprint": fingerprint,
        "engine_hash": engine_hash,
        "fill_cache": None,
    }


def extract_features(resp: dict[str, Any]) -> dict[str, float | bool]:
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
    log_length_known = reference_ms > 0 and learner_ms > 0
    return {
        "phoneErrorRate": float(diff.get("phoneme_error_rate") or 0),
        "wordErrorRate": float(diff.get("word_error_rate") or 0),
        "flaggedShare": (flagged / words) if words else 0.0,
        "editMean": (sum(edits) / words) if words else 0.0,
        "meanWrongConfidence": (sum(confidences) / len(confidences)) if confidences else 0.0,
        "acousticNorm": (float(resp.get("acoustic_distance") or 0) / words) if words else 0.0,
        "logLength": math.log(learner_ms / reference_ms) if log_length_known else 0.0,
        "logLengthKnown": log_length_known,
    }


def baseline_upstream(f: dict[str, Any], resp: dict[str, Any]) -> float:
    acoustic = 100 * (1 - ((float(resp.get("acoustic_distance") or 0) - ACOUSTIC_GOOD) / (ACOUSTIC_BAD - ACOUSTIC_GOOD)))
    return (
        0.3 * clip(acoustic)
        + 0.4 * clip(100 * (1 - f["phoneErrorRate"]))
        + 0.3 * clip(100 * (1 - f["wordErrorRate"]))
    )


def fit_affine(xs: Iterable[float], ys: Iterable[float]) -> tuple[float, float]:
    x = np.asarray(list(xs), dtype=float)
    y = np.asarray(list(ys), dtype=float)
    if len(x) < 2 or float(np.std(x)) == 0.0:
        return 0.0, float(y.mean()) if len(y) else 0.0
    slope, intercept = np.polyfit(x, y, 1)
    return float(slope), float(intercept)


def predict_affine(value: float, slope: float, intercept: float) -> float:
    return clip(slope * float(value) + intercept)


def fit_ridge(x: np.ndarray, y: np.ndarray, lam: float = 1.0) -> tuple[float, np.ndarray, np.ndarray, np.ndarray]:
    x = np.asarray(x, dtype=float)
    y = np.asarray(y, dtype=float)
    means = x.mean(axis=0)
    sds = x.std(axis=0)
    sds[sds == 0] = 1.0
    z = (x - means) / sds
    intercept = float(y.mean())
    weights = np.linalg.solve(z.T @ z + lam * np.eye(z.shape[1]), z.T @ (y - intercept))
    return intercept, weights, means, sds


def ridge_rating_vector(vector: np.ndarray, intercept: float, weights: np.ndarray,
                        means: np.ndarray, sds: np.ndarray) -> float:
    z = (np.asarray(vector, dtype=float) - means) / sds
    return float(intercept) + float(z @ weights)


def ridge_predict_vector(vector: np.ndarray, intercept: float, weights: np.ndarray,
                         means: np.ndarray, sds: np.ndarray) -> float:
    return clip(ridge_rating_vector(vector, intercept, weights, means, sds) * 10.0)


def _ridge_feature_vector(features: dict[str, Any], means: np.ndarray) -> np.ndarray:
    vector = []
    for index, name in enumerate(FEATURES):
        if name == "logLength" and not features.get("logLengthKnown", True):
            vector.append(float(means[index]))
        else:
            vector.append(float(features[name]))
    return np.asarray(vector)


def ridge_rating(features: dict[str, Any], intercept: float, weights: np.ndarray,
                 means: np.ndarray, sds: np.ndarray) -> float:
    return ridge_rating_vector(_ridge_feature_vector(features, means), intercept, weights, means, sds)


def predict_ridge(features: dict[str, Any], intercept: float, weights: np.ndarray,
                  means: np.ndarray, sds: np.ndarray) -> float:
    return clip(ridge_rating(features, intercept, weights, means, sds) * 10.0)


def _rankdata(values: np.ndarray) -> np.ndarray:
    order = np.argsort(values, kind="mergesort")
    sorted_values = values[order]
    ranks = np.empty(len(values), dtype=float)
    index = 0
    while index < len(values):
        end = index
        while end + 1 < len(values) and sorted_values[end + 1] == sorted_values[index]:
            end += 1
        ranks[order[index:end + 1]] = (index + end) / 2.0 + 1.0
        index = end + 1
    return ranks


def spearman(human: Iterable[float], predicted: Iterable[float]) -> float:
    a = np.asarray(list(human), dtype=float)
    b = np.asarray(list(predicted), dtype=float)
    if len(a) < 2:
        return 0.0
    ra = _rankdata(a)
    rb = _rankdata(b)
    if float(np.std(ra)) == 0.0 or float(np.std(rb)) == 0.0:
        return 0.0
    return float(np.corrcoef(ra, rb)[0, 1])


def metrics(human: Iterable[float], predicted: Iterable[float]) -> dict[str, float]:
    h = np.asarray(list(human), dtype=float)
    p = np.asarray(list(predicted), dtype=float)
    return {
        "spearman": spearman(h, p),
        "mae": float(np.mean(np.abs(h * 10.0 - p))) if len(h) else 0.0,
    }


def speaker_grouped_folds(items: list[dict[str, Any]], k: int, seed: int) -> list[list[dict[str, Any]]]:
    """Assign whole speakers to balanced folds (greedy by row count)."""
    speakers = sorted({item["row"]["speaker"] for item in items})
    if not speakers:
        return []
    k = max(2, min(k, len(speakers)))
    rng = np.random.default_rng(seed)
    shuffled = list(speakers)
    rng.shuffle(shuffled)
    groups = {speaker: [item for item in items if item["row"]["speaker"] == speaker] for speaker in shuffled}
    folds: list[list[dict[str, Any]]] = [[] for _ in range(k)]
    counts = [0] * k
    for speaker in shuffled:
        target = int(np.argmin(counts))
        folds[target].extend(groups[speaker])
        counts[target] += len(groups[speaker])
    return folds


def cluster_bootstrap(items: list[dict[str, Any]], statistic: Callable[[list[dict[str, Any]]], dict[str, float]],
                      reps: int = 2000, seed: int = 7) -> dict[str, dict[str, float]]:
    """Speaker-clustered bootstrap CI for a statistic returning numeric values."""
    by_speaker: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for item in items:
        by_speaker[item["row"]["speaker"]].append(item)
    speakers = sorted(by_speaker)
    if not speakers:
        return {}
    rng = np.random.default_rng(seed)
    samples: dict[str, list[float]] = defaultdict(list)
    for _ in range(reps):
        picked = rng.choice(speakers, size=len(speakers), replace=True)
        sample = [item for speaker in picked for item in by_speaker[speaker]]
        result = statistic(sample)
        for key, value in result.items():
            samples[key].append(float(value))
    out = {}
    for key, values in samples.items():
        arr = np.asarray(values, dtype=float)
        out[key] = {
            "mean": float(arr.mean()),
            "ci_low": float(np.percentile(arr, 2.5)),
            "ci_high": float(np.percentile(arr, 97.5)),
        }
    return out
