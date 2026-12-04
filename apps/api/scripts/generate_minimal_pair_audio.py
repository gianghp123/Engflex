"""Generate the static one-word MP3s for the minimal-pairs card.

The web card mirrors the Go pair list in
internal/voice/pronunciation/minimal_pairs.go; this script reads that list so
the audio set cannot drift from the content. Each unique word is synthesized
with the lesson-model voice (en-US-JennyNeural) and written to
apps/web/public/audio/minimal-pairs/<slug>.mp3. Re-runs are idempotent.

The slug rule must match wordAudioSrc() in
apps/web/src/features/lessons/components/speaking/minimal-pairs-card.tsx:
lowercase, then every run of non-[a-z0-9] becomes "-".

Usage (from apps/api):
    uv run --with edge-tts scripts/generate_minimal_pair_audio.py [--force]
"""

from __future__ import annotations

import argparse
import asyncio
import io
import re
from pathlib import Path

import edge_tts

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


async def main(force: bool) -> None:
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


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--force", action="store_true", help="re-synthesize existing files"
    )
    args = parser.parse_args()
    asyncio.run(main(args.force))
