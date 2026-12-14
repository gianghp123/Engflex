"""Generate the one-word MP3s for the minimal-pairs card and upload to MinIO.

The web card mirrors the Go pair list in
internal/voice/pronunciation/minimal_pairs.go; this script reads that list so
the audio set cannot drift from the content. Each unique word is synthesized
with the lesson-model voice (en-US-JennyNeural), staged under
apps/web/public/audio/minimal-pairs/<slug>.mp3 (gitignored), and uploaded to
the lesson-audio bucket as minimal-pairs/<slug>.mp3 — the web serves it at
/api/media/minimal-pairs/<slug>.mp3. Re-runs are idempotent (overwrite).

The slug rule must match wordAudioSrc() in
apps/web/src/features/lessons/components/speaking/minimal-pairs-card.tsx:
lowercase, then every run of non-[a-z0-9] becomes "-".

Usage (from apps/api):
    uv run --with edge-tts --with minio --with python-dotenv \
        scripts/generate_minimal_pair_audio.py [--force] [--skip-upload]
"""

from __future__ import annotations

import argparse
import asyncio
import io
import os
import re
import sys
from pathlib import Path

import edge_tts
from dotenv import load_dotenv

VOICE = "en-US-JennyNeural"
API_DIR = Path(__file__).resolve().parents[1]
GO_PAIRS = API_DIR / "internal/voice/pronunciation/minimal_pairs.go"
OUT_DIR = API_DIR.parent / "web/public/audio/minimal-pairs"
PAIR_RE = re.compile(r'\{A:\s*"([^"]+)",\s*B:\s*"([^"]+)"')


def slug(word: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", word.lower()).strip("-")


def words() -> list[str]:
    pairs = PAIR_RE.findall(GO_PAIRS.read_text(encoding="utf-8"))
    if len(pairs) != 26:
        raise SystemExit(
            f"expected 26 pairs, parsed {len(pairs)} from {GO_PAIRS}; "
            "update PAIR_RE if the Go list was reformatted"
        )
    return sorted({word for pair in pairs for word in pair}, key=str.casefold)


async def synth(word: str) -> bytes:
    out = io.BytesIO()
    async for chunk in edge_tts.Communicate(word, VOICE).stream():
        if chunk["type"] == "audio":
            out.write(chunk["data"])
    data = out.getvalue()
    if not data:
        raise SystemExit(f"edge-tts produced no audio for {word!r}")
    return data


def upload_all(all_words: list[str]) -> None:
    """PUT every staged MP3 to lesson-audio/minimal-pairs/<slug>.mp3."""
    from minio import Minio

    load_dotenv(API_DIR / ".env")
    endpoint = os.environ.get("MINIO_ENDPOINT", "http://localhost:9000")
    client = Minio(
        endpoint.replace("http://", "").replace("https://", ""),
        access_key=os.environ["MINIO_ROOT_USER"],
        secret_key=os.environ["MINIO_ROOT_PASSWORD"],
        secure=endpoint.startswith("https://"),
    )
    bucket = os.environ.get("MINIO_BUCKET", "lesson-audio")
    if not client.bucket_exists(bucket):
        sys.exit(f"bucket {bucket!r} does not exist — run `docker compose up -d minio minio-init`")
    for word in all_words:
        name = f"{slug(word)}.mp3"
        data = (OUT_DIR / name).read_bytes()
        client.put_object(
            bucket,
            f"minimal-pairs/{name}",
            io.BytesIO(data),
            length=len(data),
            content_type="audio/mpeg",
        )
    print(f"uploaded {len(all_words)} object(s) to {bucket}/minimal-pairs/")


async def main(force: bool, skip_upload: bool) -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    all_words = words()
    todo = [
        word
        for word in all_words
        if force or not (OUT_DIR / f"{slug(word)}.mp3").exists()
    ]
    print(
        f"{len(todo)} word(s) to synthesize "
        f"({len(all_words) - len(todo)} up to date)"
    )
    for word in todo:
        path = OUT_DIR / f"{slug(word)}.mp3"
        path.write_bytes(await synth(word))
        print(
            f"  {word} -> {path.relative_to(API_DIR.parent)} "
            f"({path.stat().st_size} bytes)"
        )
    if not skip_upload:
        upload_all(all_words)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--force", action="store_true", help="re-synthesize existing files"
    )
    parser.add_argument(
        "--skip-upload",
        action="store_true",
        help="generate local files only; do not upload to MinIO",
    )
    args = parser.parse_args()
    asyncio.run(main(args.force, args.skip_upload))
