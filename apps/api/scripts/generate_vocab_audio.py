#!/usr/bin/env python3
"""Generate word audio with Kokoro-82M int8 and upload it to MinIO.

Writes `lesson-audio/vocab/<slug>.mp3` and records the object key on
`vocabulary_items.details.audioUs` only after a successful upload. Idempotent:
rows that already carry audioUs are skipped unless --force.
"""

from __future__ import annotations

import argparse
import hashlib
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

KOKORO_URL = "https://github.com/thewh1teagle/kokoro-onnx/releases/download/model-files-v1.1/kokoro-v1.0.int8.onnx"
KOKORO_SHA256 = "ae315a79b623f244700e4afb9246c46a26066782e049ba174bf3ba433970ee9c"
VOICES_URL = "https://github.com/thewh1teagle/kokoro-onnx/releases/download/model-files-v1.1/voices-v1.0.bin"
VOICES_SHA256 = "bca610b8308e8d99f32e6fe4197e7ec01679264efed0cac9140fe9c29f1fbf7d"

VOICE = "af_heart"
SPEED = 1.0
BUCKET = "lesson-audio"
HETERONYMS = ("read", "live", "record", "present", "object", "close", "use", "wind", "tear", "lead")

DATA_DIR = Path(__file__).resolve().parent / "data" / "kokoro"
MODEL_PATH = DATA_DIR / "kokoro-v1.0.int8.onnx"
VOICES_PATH = DATA_DIR / "voices-v1.0.bin"


def _load_dotenv() -> None:
    env_path = Path(__file__).resolve().parent.parent / ".env"
    if not env_path.exists():
        return
    for line in env_path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        os.environ.setdefault(key.strip(), value.strip().strip('"'))


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def slugify(term: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", term.lower()).strip("-")


def preflight() -> None:
    if subprocess.run(["ffmpeg", "-version"], capture_output=True).returncode != 0:
        raise SystemExit("ffmpeg is required on PATH")
    for path, expected, url in ((MODEL_PATH, KOKORO_SHA256, KOKORO_URL), (VOICES_PATH, VOICES_SHA256, VOICES_URL)):
        if not path.exists():
            raise SystemExit(f"missing {path}; download {url} and place it there")
        actual = _sha256(path)
        if actual != expected:
            raise SystemExit(f"sha256 mismatch for {path}: expected {expected}, got {actual}")


def load_rows(conn, force: bool):
    where = "created_by_user_id IS NULL AND status = 'published' AND definition <> ''"
    if not force:
        where += " AND coalesce(details->>'audioUs','') = ''"
    with conn.cursor() as cur:
        cur.execute(f"SELECT id, term, cefr, details->>'audioUs' FROM vocabulary_items WHERE {where} ORDER BY term")
        return cur.fetchall()


def existing_count(conn) -> int:
    with conn.cursor() as cur:
        cur.execute("""
            SELECT count(*) FROM vocabulary_items
            WHERE created_by_user_id IS NULL AND status = 'published' AND definition <> ''
              AND coalesce(details->>'audioUs','') <> ''
        """)
        return cur.fetchone()[0]


def listen_list(rows) -> list[tuple[str, str]]:
    present = {row[1].lower(): row for row in rows}
    picks = [present[word] for word in HETERONYMS if word in present]
    longest = sorted(rows, key=lambda row: (-len(row[1]), row[1]))[: max(0, 20 - len(picks))]
    return [(row[1], row[2]) for row in picks + longest]


def make_key(term: str, used: dict[str, str]) -> str:
    """Reuse a term's existing key; hash a slug that another term already owns."""
    slug = slugify(term) or "word"
    owner = used.get(slug)
    if owner is not None and owner != term:
        slug = f"{slug}-{hashlib.sha1(term.encode()).hexdigest()[:8]}"
    used[slug] = term
    return f"vocab/{slug}.mp3"


def synthesize(kokoro, term: str, stage_dir: Path) -> Path:
    import soundfile as sf

    audio, sample_rate = kokoro.create(term, voice=VOICE, speed=SPEED, lang="en-us")
    wav_path = stage_dir / "word.wav"
    mp3_path = stage_dir / "word.mp3"
    sf.write(wav_path, audio, sample_rate)
    subprocess.run(
        ["ffmpeg", "-loglevel", "error", "-y", "-i", str(wav_path),
         "-codec:a", "libmp3lame", "-qscale:a", "4", str(mp3_path)],
        check=True,
    )
    wav_path.unlink(missing_ok=True)
    return mp3_path


def report(rows, done: int, listen) -> None:
    by_cefr: dict[str, int] = {}
    for row in rows:
        by_cefr[row[2]] = by_cefr.get(row[2], 0) + 1
    print(f"already with audioUs: {done}")
    print(f"to synthesize:        {len(rows)}")
    if rows:
        print("per CEFR: " + ", ".join(f"{level}={by_cefr.get(level, 0)}" for level in ("A1", "A2", "B1", "B2", "C1", "C2")))
        print("listen before the full upload (longest + heteronyms):")
        for term, cefr in listen:
            print(f"  - {term} [{cefr}]")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Generate Kokoro word audio into MinIO.")
    parser.add_argument("--dry-run", action="store_true", help="report only; synthesize nothing")
    parser.add_argument("--force", action="store_true", help="regenerate rows that already have audioUs")
    parser.add_argument("--limit", type=int, default=0, help="cap rows (debugging)")
    parser.add_argument("--stage-dir", type=Path, help="keep generated MP3s here (review)")
    parser.add_argument("--skip-upload", action="store_true", help="synthesize to --stage-dir without MinIO/DB writes")
    args = parser.parse_args(argv)

    _load_dotenv()
    database_url = os.environ.get("DATABASE_URL")
    if not database_url:
        raise SystemExit("DATABASE_URL is required (apps/api/.env)")

    import psycopg

    with psycopg.connect(database_url) as conn:
        rows = load_rows(conn, args.force)
        if args.limit:
            rows = rows[: args.limit]
        report(rows, existing_count(conn), listen_list(rows))
        if args.dry_run or not rows:
            return 0
        preflight()

    from minio import Minio
    from minio.error import S3Error

    client = None
    db = None
    if not args.skip_upload:
        endpoint = os.environ.get("MINIO_ENDPOINT", "http://localhost:9000")
        secure = endpoint.startswith("https://")
        access_key = os.environ.get("MINIO_ROOT_USER")
        secret_key = os.environ.get("MINIO_ROOT_PASSWORD")
        if not access_key or not secret_key:
            raise SystemExit("MINIO_ROOT_USER and MINIO_ROOT_PASSWORD are required")
        client = Minio(
            endpoint.replace("http://", "").replace("https://", ""),
            access_key=access_key,
            secret_key=secret_key,
            secure=secure,
        )
        if not client.bucket_exists(BUCKET):
            raise SystemExit(f"MinIO bucket {BUCKET} is missing; run minio-init")
        db = psycopg.connect(database_url)

    from kokoro_onnx import Kokoro

    kokoro = Kokoro(str(MODEL_PATH), str(VOICES_PATH))
    stage = args.stage_dir or Path(tempfile.mkdtemp(prefix="vocab-audio-"))
    stage.mkdir(parents=True, exist_ok=True)
    used: dict[str, str] = {}
    if db is not None:
        with db.cursor() as cur:
            cur.execute("SELECT term, details->>'audioUs' FROM vocabulary_items WHERE coalesce(details->>'audioUs','') <> ''")
            for term, key in cur.fetchall():
                stem = Path(key).stem
                if stem not in used:
                    used[stem] = term
    failures = 0
    uploaded = 0
    for index, (item_id, term, _cefr, _existing) in enumerate(rows, start=1):
        key = make_key(term, used)
        try:
            mp3 = synthesize(kokoro, term, stage)
            if not args.skip_upload:
                client.fput_object(BUCKET, key, str(mp3), content_type="audio/mpeg")
                with db.cursor() as cur:
                    cur.execute(
                        "UPDATE vocabulary_items SET details = details || jsonb_build_object('audioUs', %s::text) WHERE id = %s",
                        (key, item_id),
                    )
                db.commit()
                uploaded += 1
            if args.stage_dir:
                mp3.replace(stage / Path(key).name)
            else:
                mp3.unlink(missing_ok=True)
        except (S3Error, OSError, RuntimeError, ValueError, subprocess.CalledProcessError) as exc:
            failures += 1
            print(f"FAILED {term}: {exc}", file=sys.stderr)
        if index % 25 == 0 or index == len(rows):
            print(f"progress: {index}/{len(rows)} uploaded={uploaded} failures={failures}")

    if db is not None:
        db.close()
    print(f"done: uploaded={uploaded} failures={failures} stage={stage}")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
