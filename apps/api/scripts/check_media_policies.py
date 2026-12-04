"""Probe runtime MinIO URLs to prove public media / private JSON."""

from __future__ import annotations

import argparse
import json
import urllib.error
import urllib.request
from pathlib import Path

JSON_STATUSES = {403, 404}
MEDIA_STATUSES = {200, 206}


def is_ok(kind: str, status: int) -> bool:
    return status in (JSON_STATUSES if kind == "json" else MEDIA_STATUSES)


def probe(url: str, kind: str) -> int:
    if kind not in ("json", "media"):
        raise ValueError(f"unknown probe kind: {kind!r}")
    request = urllib.request.Request(url, headers={"Range": "bytes=0-1"} if kind == "media" else {})
    try:
        with urllib.request.urlopen(request, timeout=15) as response:
            status = response.status
    except urllib.error.HTTPError as error:
        status = error.code
    except (urllib.error.URLError, TimeoutError) as error:
        raise SystemExit(f"{kind} probe failed: {url} -> {error}")
    if not is_ok(kind, status):
        raise SystemExit(f"{kind} probe failed: {url} -> {status}")
    return status


def check(endpoint: str, samples: list[dict]) -> dict[str, int]:
    return {sample["url"]: probe(endpoint.rstrip("/") + sample["url"], sample["kind"]) for sample in samples}


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--endpoint", required=True)
    parser.add_argument("--samples", type=Path, required=True, help="JSON list of {kind,url}")
    args = parser.parse_args()
    samples = json.loads(args.samples.read_text(encoding="utf-8"))
    results = check(args.endpoint, samples)
    print(json.dumps(results, indent=2))


if __name__ == "__main__":
    main()
