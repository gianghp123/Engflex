#!/usr/bin/env python3
"""Generate Kokoro word/example audio for the word game and upload to MinIO.

Writes `lesson-audio/word-game/chapters/<ord>/word.mp3` and
`lesson-audio/word-game/chapters/<ord>/examples/<ordinal>.mp3`, recording each
object key on word_game_chapters.word_audio_key /
word_game_chapter_examples.audio_key only after a successful upload. Idempotent:
rows that already carry a key are skipped unless --force.
"""
from __future__ import annotations

import argparse
import hashlib
import os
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


def preflight() -> None:
    if subprocess.run(["ffmpeg", "-version"], capture_output=True).returncode != 0:
        raise SystemExit("ffmpeg is required on PATH")
    for path, expected, url in ((MODEL_PATH, KOKORO_SHA256, KOKORO_URL), (VOICES_PATH, VOICES_SHA256, VOICES_URL)):
        if not path.exists():
            raise SystemExit(f"missing {path}; download {url} and place it there")
        if _sha256(path) != expected:
            raise SystemExit(f"sha256 mismatch for {path}")


def synthesize(kokoro, text: str, stage_dir: Path) -> Path:
    import soundfile as sf

    audio, sample_rate = kokoro.create(text, voice=VOICE, speed=SPEED, lang="en-us")
    wav_path = stage_dir / "clip.wav"
    mp3_path = stage_dir / "clip.mp3"
    sf.write(wav_path, audio, sample_rate)
    subprocess.run(
        ["ffmpeg", "-loglevel", "error", "-y", "-i", str(wav_path),
         "-codec:a", "libmp3lame", "-qscale:a", "4", str(mp3_path)],
        check=True,
    )
    wav_path.unlink(missing_ok=True)
    return mp3_path


def load_targets(conn, world: int, force: bool):
    chapter_where = "world = %s"
    if not force:
        chapter_where += " AND word_audio_key = ''"
    with conn.cursor() as cur:
        cur.execute(f"SELECT ord, text FROM word_game_chapters WHERE {chapter_where} ORDER BY ord", (world,))
        chapters = cur.fetchall()
        example_where = "c.world = %s"
        if not force:
            example_where += " AND e.audio_key = ''"
        cur.execute(
            f"SELECT c.ord, e.ordinal, e.text FROM word_game_chapter_examples e "
            f"JOIN word_game_chapters c ON c.id = e.chapter_id WHERE {example_where} "
            f"ORDER BY c.ord, e.ordinal",
            (world,),
        )
        examples = cur.fetchall()
    return chapters, examples


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Generate Kokoro word-game audio into MinIO.")
    parser.add_argument("--world", type=int, default=1)
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--force", action="store_true")
    parser.add_argument("--skip-upload", action="store_true")
    parser.add_argument("--stage-dir", type=Path)
    args = parser.parse_args(argv)

    _load_dotenv()
    database_url = os.environ.get("DATABASE_URL")
    if not database_url:
        raise SystemExit("DATABASE_URL is required (apps/api/.env)")
    import psycopg

    with psycopg.connect(database_url) as conn:
        chapters, examples = load_targets(conn, args.world, args.force)
        print(f"world {args.world}: {len(chapters)} word clips, {len(examples)} example clips to synthesize")
        if args.dry_run or (not chapters and not examples):
            return 0
        preflight()

    client = None
    db = None
    if not args.skip_upload:
        endpoint = os.environ.get("MINIO_ENDPOINT", "http://localhost:9000")
        secure = endpoint.startswith("https://")
        access_key = os.environ.get("MINIO_ROOT_USER")
        secret_key = os.environ.get("MINIO_ROOT_PASSWORD")
        if not access_key or not secret_key:
            raise SystemExit("MINIO_ROOT_USER and MINIO_ROOT_PASSWORD are required")
        from minio import Minio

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
    stage = args.stage_dir or Path(tempfile.mkdtemp(prefix="word-game-audio-"))
    stage.mkdir(parents=True, exist_ok=True)
    failures = 0
    uploaded = 0

    for ord_, text in chapters:
        key = f"word-game/chapters/{ord_}/word.mp3"
        try:
            mp3 = synthesize(kokoro, text, stage)
            if not args.skip_upload:
                client.fput_object(BUCKET, key, str(mp3), content_type="audio/mpeg")
                with db.cursor() as cur:
                    cur.execute("UPDATE word_game_chapters SET word_audio_key = %s WHERE ord = %s", (key, ord_))
                db.commit()
                uploaded += 1
            if args.stage_dir:
                (stage / f"{ord_}-word.mp3").write_bytes(mp3.read_bytes())
            mp3.unlink(missing_ok=True)
        except Exception as exc:  # noqa: BLE001 - report the row and continue
            failures += 1
            print(f"FAILED word {ord_} {text}: {exc}", file=sys.stderr)

    for ord_, ordinal, text in examples:
        key = f"word-game/chapters/{ord_}/examples/{ordinal}.mp3"
        try:
            mp3 = synthesize(kokoro, text, stage)
            if not args.skip_upload:
                client.fput_object(BUCKET, key, str(mp3), content_type="audio/mpeg")
                with db.cursor() as cur:
                    cur.execute(
                        "UPDATE word_game_chapter_examples e SET audio_key = %s "
                        "FROM word_game_chapters c WHERE c.id = e.chapter_id AND c.ord = %s AND e.ordinal = %s",
                        (key, ord_, ordinal),
                    )
                db.commit()
                uploaded += 1
            if args.stage_dir:
                (stage / f"{ord_}-{ordinal}.mp3").write_bytes(mp3.read_bytes())
            mp3.unlink(missing_ok=True)
        except Exception as exc:  # noqa: BLE001
            failures += 1
            print(f"FAILED example {ord_}/{ordinal}: {exc}", file=sys.stderr)

    if db is not None:
        db.close()
    print(f"done: uploaded={uploaded} failures={failures} stage={stage}")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
