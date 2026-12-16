"""Crawl free YouTube dictation data from parroto.app and import into EngFlex PostgreSQL.

Usage (from repo root):
    uv run --no-project --with playwright --with httpx --with "psycopg[binary]" --with python-dotenv \
        python scripts/crawl_parroto_dictation.py --per-category 0 --concurrency 4

Stages:
    1. Fetch categories from https://parroto.app/vi/dictation (__NEXT_DATA__).
    2. For each category, open https://parroto.app/vi/topics/<slug> in headless Chromium
       and capture the /api/lessons response, keeping only free YouTube lessons (is_pro=False, type='youtube').
    3. For each candidate (up to --per-category valid videos per category), open
       https://parroto.app/vi/lessons/dictation/<slug> in headless Chromium, extract the
       lesson object and transcript segments (start_ms, end_ms, text, ipa, translations.vi),
       verify YouTube oEmbed embeddability and thumbnail availability, normalize timestamps to
       seconds, and checkpoint progress into tmp/parroto_dictation_cache.json.
    4. Import non-empty categories, published video_exercises, and video_transcripts
       idempotently (ON CONFLICT DO NOTHING) into PostgreSQL.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import os
import re
import subprocess
import sys
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any
from urllib.parse import parse_qs, urlparse

import httpx
import psycopg
from dotenv import load_dotenv
from playwright.async_api import async_playwright

BASE_URL = "https://parroto.app"
DICTATION_URL = f"{BASE_URL}/vi/dictation"
CACHE_DEFAULT = Path("tmp/parroto_dictation_cache.json")
TOPICS_CACHE_DEFAULT = Path("tmp/parroto_topics_cache.json")
VALID_CEFR = {"A1", "A2", "B1", "B2", "C1", "C2"}
YT_ID_RE = re.compile(r"^[\w-]{11}$")

DEFAULT_CHROME_CANDIDATES = [
    os.path.expandvars(r"%LOCALAPPDATA%\ms-playwright\chromium-1255\chrome-win64\chrome.exe"),
    os.path.expandvars(r"%LOCALAPPDATA%\ms-playwright\chromium_headless_shell-1255\chrome-headless-shell-win64\chrome-headless-shell.exe"),
    r"C:\Program Files\Google\Chrome\Application\chrome.exe",
    r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe",
]


def find_chromium_executable() -> str | None:
    env_exe = os.environ.get("CHROMIUM_EXECUTABLE_PATH")
    if env_exe and Path(env_exe).is_file():
        return env_exe
    for candidate in DEFAULT_CHROME_CANDIDATES:
        if candidate and Path(candidate).is_file():
            return candidate
    return None


def extract_youtube_id(url: str | None) -> str | None:
    if not url:
        return None
    u = url.strip()
    if YT_ID_RE.match(u):
        return u
    parsed = urlparse(u)
    host = (parsed.hostname or "").lower()
    if host == "youtu.be":
        vid = parsed.path.lstrip("/").split("/")[0]
        return vid if YT_ID_RE.match(vid) else None
    if "youtube.com" in host or "youtube-nocookie.com" in host:
        if parsed.path == "/watch":
            vid = parse_qs(parsed.query).get("v", [""])[0]
            return vid if YT_ID_RE.match(vid) else None
        for prefix in ("/embed/", "/v/", "/shorts/", "/live/"):
            if parsed.path.startswith(prefix):
                vid = parsed.path[len(prefix) :].split("/")[0]
                return vid if YT_ID_RE.match(vid) else None
    m = re.search(
        r"(?:youtu\.be/|youtube\.com/(?:embed/|v/|shorts/|watch\?v=|watch\?.+&v=))([\w-]{11})",
        u,
    )
    return m.group(1) if m else None


def parse_duration_seconds(raw: Any) -> float:
    if raw is None:
        return 0.0
    if isinstance(raw, (int, float)):
        return max(0.0, float(raw))
    s = str(raw).strip()
    if not s:
        return 0.0
    if re.fullmatch(r"\d+(?:\.\d+)?", s):
        return max(0.0, float(s))
    parts = s.split(":")
    try:
        nums = [float(p) for p in parts]
    except ValueError:
        return 0.0
    if len(nums) == 2:
        return max(0.0, nums[0] * 60 + nums[1])
    if len(nums) == 3:
        return max(0.0, nums[0] * 3600 + nums[1] * 60 + nums[2])
    return 0.0


def normalize_cefr(raw: Any) -> str | None:
    if not raw:
        return None
    val = str(raw).strip().upper()
    return val if val in VALID_CEFR else None


def normalize_transcripts(
    sentences: list[dict[str, Any]], video_duration_s: float
) -> tuple[list[dict[str, Any]], dict[str, int]]:
    """Normalize Parroto millisecond sentences into second-based video_transcripts rows."""
    stats = {"total_raw": len(sentences), "kept": 0, "repaired_end": 0, "dropped": 0}
    cleaned: list[dict[str, Any]] = []

    for idx, seg in enumerate(sentences):
        content = re.sub(r"\s+", " ", str(seg.get("text") or "")).strip()
        if not content:
            stats["dropped"] += 1
            continue

        start_ms = seg.get("start_ms")
        end_ms = seg.get("end_ms")
        if start_ms is None:
            stats["dropped"] += 1
            continue

        try:
            start_s = max(0.0, round(float(start_ms) / 1000.0, 3))
        except (TypeError, ValueError):
            stats["dropped"] += 1
            continue

        end_s: float | None = None
        if end_ms is not None:
            try:
                candidate_end = round(float(end_ms) / 1000.0, 3)
                if candidate_end > start_s:
                    end_s = candidate_end
            except (TypeError, ValueError):
                end_s = None

        if end_s is None:
            # Try inferring from next sentence's start_ms
            for nxt in sentences[idx + 1 :]:
                nxt_start = nxt.get("start_ms")
                if nxt_start is not None:
                    try:
                        nxt_s = round(float(nxt_start) / 1000.0, 3)
                        if nxt_s > start_s:
                            end_s = nxt_s
                            break
                    except (TypeError, ValueError):
                        pass
            if end_s is None and video_duration_s > start_s:
                end_s = round(video_duration_s, 3)
            if end_s is not None and end_s > start_s:
                stats["repaired_end"] += 1
            else:
                stats["dropped"] += 1
                continue

        ipa_raw = str(seg.get("ipa") or "").strip().strip("/")
        translations = seg.get("translations") or {}
        vi = ""
        if isinstance(translations, dict):
            vi = str(translations.get("vi") or "").strip()

        cleaned.append(
            {
                "content": content,
                "phonetic": ipa_raw,
                "vietnamese": vi,
                "start_timestamp": start_s,
                "end_timestamp": end_s,
            }
        )

    # Sort safely by start_timestamp while preserving relative order, then assign 1-based sequence
    cleaned.sort(key=lambda item: (item["start_timestamp"], item["end_timestamp"]))
    for seq, item in enumerate(cleaned, start=1):
        item["sequence"] = seq

    stats["kept"] = len(cleaned)
    return cleaned, stats


def fetch_dictation_categories_via_curl() -> list[dict[str, Any]]:
    html = subprocess.check_output(["curl.exe", "-sL", DICTATION_URL], timeout=30).decode(
        "utf-8", errors="ignore"
    )
    m = re.search(r'<script id="__NEXT_DATA__"[^>]*>(.*?)</script>', html, re.S)
    if not m:
        raise RuntimeError("Could not locate __NEXT_DATA__ on /vi/dictation")
    nd = json.loads(m.group(1))
    cats = nd["props"]["pageProps"].get("categories", [])
    result = []
    for c in cats:
        result.append(
            {
                "id": c.get("_id"),
                "slug": c["slug"],
                "name": c["name"],
                "order": c.get("order", 0),
                "total_lessons": c.get("total_lessons", 0),
            }
        )
    return result


async def check_youtube_oembed(http: httpx.AsyncClient, yt_id: str) -> bool:
    oembed_url = f"https://www.youtube.com/oembed?url=https://www.youtube.com/watch?v={yt_id}&format=json"
    try:
        resp = await http.get(oembed_url, timeout=10.0)
        return resp.status_code == 200
    except httpx.HTTPError:
        return False


async def resolve_thumbnail_url(http: httpx.AsyncClient, parroto_thumb: str | None, yt_id: str) -> str:
    yt_fallback = f"https://i.ytimg.com/vi/{yt_id}/hqdefault.jpg"
    if not parroto_thumb:
        return yt_fallback
    thumb = parroto_thumb.strip()
    if thumb.startswith("http://assets.parroto.app"):
        thumb = "https://" + thumb[len("http://") :]
    try:
        resp = await http.head(thumb, timeout=8.0, follow_redirects=True)
        if resp.status_code == 200:
            return thumb
        if resp.status_code == 405:
            resp2 = await http.get(thumb, timeout=8.0, follow_redirects=True)
            if resp2.status_code == 200:
                return thumb
    except httpx.HTTPError:
        pass
    return yt_fallback


async def install_fast_routes(page: Any) -> None:
    blocked_types = {"image", "media", "font"}

    async def handle_route(route: Any) -> None:
        req = route.request
        url = req.url
        if req.resource_type in blocked_types:
            await route.abort()
            return
        if any(
            domain in url
            for domain in (
                "youtube.com",
                "ytimg.com",
                "googletagmanager.com",
                "google-analytics.com",
                "facebook.net",
                "doubleclick.net",
                "rive.app",
                "unpkg.com",
            )
        ):
            await route.abort()
            return
        await route.continue_()

    await page.route("**/*", handle_route)


async def extract_lesson_from_page(page: Any, slug: str) -> dict[str, Any] | None:
    url = f"{BASE_URL}/vi/lessons/dictation/{slug}"
    await page.goto(url, wait_until="domcontentloaded", timeout=30000)
    await page.wait_for_selector("#transcript-container", timeout=15000)
    data = await page.evaluate(
        """() => {
        const el = document.querySelector('#transcript-container');
        if (!el) return null;
        const key = Object.keys(el).find(k => k.startsWith('__reactFiber'));
        let node = key ? el[key] : null;
        for (let i = 0; i < 30 && node; i++) {
            const p = node.memoizedProps;
            if (p && p.lesson) {
                return p.lesson;
            }
            node = node.return;
        }
        return null;
    }"""
    )
    return data


async def crawl_parroto_async(
    per_category: int,
    topics_cache_path: Path,
    crawl_cache_path: Path,
    refresh_topics: bool = False,
    concurrency: int = 4,
) -> dict[str, Any]:
    topics_cache_path.parent.mkdir(parents=True, exist_ok=True)
    crawl_cache_path.parent.mkdir(parents=True, exist_ok=True)

    categories = fetch_dictation_categories_via_curl()
    print(f"Found {len(categories)} categories on /vi/dictation", flush=True)

    exe = find_chromium_executable()
    if not exe:
        raise RuntimeError(
            "Chromium executable not found. Set CHROMIUM_EXECUTABLE_PATH or run playwright install."
        )
    print(f"Using Chromium: {exe} (concurrency={concurrency})", flush=True)

    topics_data: dict[str, list[dict[str, Any]]] = {}
    if topics_cache_path.exists() and not refresh_topics:
        topics_data = json.loads(topics_cache_path.read_text(encoding="utf-8"))
        print(f"Loaded topic lessons cache ({len(topics_data)} categories)", flush=True)

    crawl_data: dict[str, Any] = {
        "categories": categories,
        "videos": {},
        "skipped": {},
    }
    if crawl_cache_path.exists():
        existing = json.loads(crawl_cache_path.read_text(encoding="utf-8"))
        crawl_data["videos"] = existing.get("videos", {})
        crawl_data["skipped"] = existing.get("skipped", {})
        print(
            f"Resuming from cache: {len(crawl_data['videos'])} videos, {len(crawl_data['skipped'])} skipped",
            flush=True,
        )

    seen_yt_ids: set[str] = {
        v["youtube_id"] for v in crawl_data["videos"].values() if v.get("youtube_id")
    }
    count_by_cat: dict[str, int] = {}
    for v in crawl_data["videos"].values():
        cat = v["category_slug"]
        count_by_cat[cat] = count_by_cat.get(cat, 0) + 1

    async with async_playwright() as pw, httpx.AsyncClient(
        headers={"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/130.0.0.0"}
    ) as http:
        browser = await pw.chromium.launch(headless=True, executable_path=exe)
        context = await browser.new_context(viewport={"width": 1280, "height": 800})

        # Stage 1: fetch topic lesson lists where missing
        missing_cats = [c for c in categories if c["slug"] not in topics_data]
        if missing_cats:
            topic_page = await context.new_page()
            await install_fast_routes(topic_page)
            for cat in missing_cats:
                cslug = cat["slug"]
                captured: list[dict[str, Any]] = []

                async def on_resp(resp: Any, bucket: list[dict[str, Any]] = captured) -> None:
                    if "/api/lessons?" in resp.url and resp.status == 200:
                        try:
                            bucket.append(await resp.json())
                        except Exception:
                            pass

                topic_page.on("response", on_resp)
                try:
                    await topic_page.goto(
                        f"{BASE_URL}/vi/topics/{cslug}", wait_until="domcontentloaded", timeout=30000
                    )
                    for _ in range(48):
                        if captured:
                            break
                        await topic_page.wait_for_timeout(250)
                finally:
                    topic_page.remove_listener("response", on_resp)

                lessons = []
                if captured:
                    lessons = captured[0].get("data", {}).get("data", {}).get("lessons", [])
                topics_data[cslug] = lessons
                free_yt = [
                    l for l in lessons if not l.get("is_pro") and l.get("type") == "youtube"
                ]
                print(
                    f"  [topic] {cslug}: total={len(lessons)}, free_youtube={len(free_yt)}",
                    flush=True,
                )
                topics_cache_path.write_text(
                    json.dumps(topics_data, ensure_ascii=False), encoding="utf-8"
                )
            await topic_page.close()

        # Stage 2: enqueue untried free YouTube candidates
        queue: asyncio.Queue[tuple[dict[str, Any], dict[str, Any]]] = asyncio.Queue()
        queued_slugs: set[str] = set()
        for cat in categories:
            cslug = cat["slug"]
            lessons = topics_data.get(cslug, [])
            candidates = [
                l for l in lessons if not l.get("is_pro") and l.get("type") == "youtube"
            ]
            current_count = count_by_cat.get(cslug, 0)
            if per_category > 0 and current_count >= per_category:
                continue
            for cand in candidates:
                vslug = cand.get("slug")
                if not vslug or vslug in queued_slugs:
                    continue
                if vslug in crawl_data["videos"] or vslug in crawl_data["skipped"]:
                    continue
                queued_slugs.add(vslug)
                await queue.put((cat, cand))

        total_queued = queue.qsize()
        print(f"Queued {total_queued} untried free YouTube candidates", flush=True)

        lock = asyncio.Lock()
        processed = 0
        added_new = 0

        async def worker(worker_id: int) -> None:
            nonlocal processed, added_new
            page = await context.new_page()
            await install_fast_routes(page)
            try:
                while True:
                    try:
                        cat, cand = queue.get_nowait()
                    except asyncio.QueueEmpty:
                        break
                    cslug = cat["slug"]
                    vslug = cand["slug"]
                    try:
                        async with lock:
                            if per_category > 0 and count_by_cat.get(cslug, 0) >= per_category:
                                continue
                            if vslug in crawl_data["videos"] or vslug in crawl_data["skipped"]:
                                continue

                        try:
                            lesson = await extract_lesson_from_page(page, vslug)
                        except Exception as exc:
                            async with lock:
                                crawl_data["skipped"][vslug] = f"page_error: {type(exc).__name__}"
                                processed += 1
                            continue

                        if not lesson:
                            async with lock:
                                crawl_data["skipped"][vslug] = "no_lesson_prop"
                                processed += 1
                            continue
                        if lesson.get("is_pro"):
                            async with lock:
                                crawl_data["skipped"][vslug] = "is_pro"
                                processed += 1
                            continue
                        if lesson.get("type") != "youtube":
                            async with lock:
                                crawl_data["skipped"][vslug] = f"type:{lesson.get('type')}"
                                processed += 1
                            continue

                        yt_id = extract_youtube_id(lesson.get("url"))
                        if not yt_id:
                            async with lock:
                                crawl_data["skipped"][vslug] = "bad_youtube_url"
                                processed += 1
                            continue

                        async with lock:
                            if yt_id in seen_yt_ids:
                                crawl_data["skipped"][vslug] = f"duplicate_yt:{yt_id}"
                                processed += 1
                                continue

                        oembed_ok, thumb_url = await asyncio.gather(
                            check_youtube_oembed(http, yt_id),
                            resolve_thumbnail_url(http, cand.get("thumbnail"), yt_id),
                        )
                        if not oembed_ok:
                            async with lock:
                                crawl_data["skipped"][vslug] = f"oembed_failed:{yt_id}"
                                processed += 1
                            continue

                        duration_s = parse_duration_seconds(
                            lesson.get("duration") or cand.get("duration")
                        )
                        sentences = lesson.get("sentence_ids") or []
                        transcripts, tstats = normalize_transcripts(sentences, duration_s)
                        if not transcripts:
                            async with lock:
                                crawl_data["skipped"][vslug] = "empty_transcripts"
                                processed += 1
                            continue

                        if duration_s <= 0:
                            duration_s = transcripts[-1]["end_timestamp"]

                        cefr = normalize_cefr(lesson.get("difficulty") or cand.get("difficulty"))
                        title = str(lesson.get("title") or cand.get("title") or vslug).strip()
                        desc = str(lesson.get("description") or "").strip()

                        async with lock:
                            if (
                                (per_category > 0 and count_by_cat.get(cslug, 0) >= per_category)
                                or yt_id in seen_yt_ids
                                or vslug in crawl_data["videos"]
                            ):
                                if yt_id in seen_yt_ids and vslug not in crawl_data["videos"]:
                                    crawl_data["skipped"][vslug] = f"duplicate_yt:{yt_id}"
                                processed += 1
                                continue

                            crawl_data["videos"][vslug] = {
                                "slug": vslug,
                                "category_slug": cslug,
                                "category_name": cat["name"],
                                "title": title,
                                "description": desc,
                                "youtube_id": yt_id,
                                "video_url": f"https://www.youtube.com/watch?v={yt_id}",
                                "thumbnail_url": thumb_url,
                                "cefr_level": cefr,
                                "duration": round(duration_s, 3),
                                "transcripts": transcripts,
                                "transcript_stats": tstats,
                            }
                            seen_yt_ids.add(yt_id)
                            count_by_cat[cslug] = count_by_cat.get(cslug, 0) + 1
                            processed += 1
                            added_new += 1
                            print(
                                f"  [{processed}/{total_queued}] +{cslug}/{vslug} (yt={yt_id}, cefr={cefr}, dur={duration_s:.1f}s, segs={len(transcripts)}, rep={tstats['repaired_end']})",
                                flush=True,
                            )
                            if processed % 10 == 0:
                                crawl_cache_path.write_text(
                                    json.dumps(crawl_data, ensure_ascii=False), encoding="utf-8"
                                )
                    finally:
                        queue.task_done()
            finally:
                await page.close()

        num_workers = max(1, min(concurrency, max(1, total_queued)))
        await asyncio.gather(*(worker(i) for i in range(num_workers)))
        await browser.close()

    crawl_cache_path.write_text(
        json.dumps(crawl_data, ensure_ascii=False), encoding="utf-8"
    )
    print(f"Crawl finished: added={added_new}, total_cached={len(crawl_data['videos'])}, skipped={len(crawl_data['skipped'])}", flush=True)
    return crawl_data


def resolve_database_url() -> str:
    load_dotenv(Path("apps/api/.env"))
    load_dotenv(Path(".env"))
    if os.environ.get("DATABASE_URL"):
        return os.environ["DATABASE_URL"]
    host = os.environ.get("DB_HOST", "localhost")
    port = os.environ.get("DB_PORT", "5777")
    user = os.environ.get("DB_USER", "postgres")
    pw = os.environ.get("DB_PASSWORD", "postgres")
    name = os.environ.get("DB_NAME", "engflex")
    sslmode = os.environ.get("DB_SSLMODE", "disable")
    return f"postgres://{user}:{pw}@{host}:{port}/{name}?sslmode={sslmode}"


def import_into_postgres(crawl_data: dict[str, Any], dry_run: bool = False) -> dict[str, int]:
    videos_dict: dict[str, dict[str, Any]] = crawl_data.get("videos", {})
    videos = list(videos_dict.values())
    categories_meta = crawl_data.get("categories", [])

    # Keep only categories that actually have at least 1 crawled video
    used_cat_slugs = {v["category_slug"] for v in videos}
    active_categories = [c for c in categories_meta if c["slug"] in used_cat_slugs]

    if dry_run:
        return {
            "categories": len(active_categories),
            "videos": len(videos),
            "transcripts": sum(len(v["transcripts"]) for v in videos),
        }

    db_url = resolve_database_url()
    base_time = datetime.now(timezone.utc)

    inserted_cats = 0
    inserted_videos = 0
    inserted_transcripts = 0

    with psycopg.connect(db_url) as conn:
        with conn.cursor() as cur:
            cat_ids: dict[str, str] = {}
            for idx, cat in enumerate(active_categories):
                cslug = cat["slug"]
                cname = cat["name"]
                cid = str(uuid.uuid5(uuid.NAMESPACE_URL, f"parroto:video_category:{cslug}"))
                ts = base_time - timedelta(minutes=idx)
                cur.execute(
                    """
                    INSERT INTO video_categories (id, slug, name, created_at, updated_at)
                    VALUES (%s, %s, %s, %s, %s)
                    ON CONFLICT (slug) DO NOTHING
                    RETURNING id
                    """,
                    (cid, cslug, cname, ts, ts),
                )
                row = cur.fetchone()
                if row:
                    inserted_cats += 1
                    cat_ids[cslug] = str(row[0])
                else:
                    cur.execute("SELECT id FROM video_categories WHERE slug = %s", (cslug,))
                    cat_ids[cslug] = str(cur.fetchone()[0])

            for v_idx, v in enumerate(videos):
                vslug = v["slug"]
                vid = str(uuid.uuid5(uuid.NAMESPACE_URL, f"parroto:video_exercise:{vslug}"))
                ts = base_time - timedelta(minutes=v_idx)
                cid = cat_ids[v["category_slug"]]
                cur.execute(
                    """
                    INSERT INTO video_exercises (
                        id, slug, category_id, title, description,
                        video_url, thumbnail_url, cefr_level, duration,
                        status, created_at, updated_at
                    )
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, 'published', %s, %s)
                    ON CONFLICT (slug) DO NOTHING
                    RETURNING id
                    """,
                    (
                        vid,
                        vslug,
                        cid,
                        v["title"],
                        v["description"],
                        v["video_url"],
                        v["thumbnail_url"],
                        v["cefr_level"],
                        v["duration"],
                        ts,
                        ts,
                    ),
                )
                row = cur.fetchone()
                if not row:
                    continue
                inserted_videos += 1
                exercise_id = str(row[0])

                transcript_rows = [
                    (
                        str(
                            uuid.uuid5(
                                uuid.NAMESPACE_URL,
                                f"parroto:video_transcript:{vslug}:{t['sequence']}",
                            )
                        ),
                        exercise_id,
                        t["sequence"],
                        t["content"],
                        t["phonetic"] or None,
                        t["vietnamese"] or None,
                        t["start_timestamp"],
                        t["end_timestamp"],
                        ts,
                        ts,
                    )
                    for t in v["transcripts"]
                ]
                cur.executemany(
                    """
                    INSERT INTO video_transcripts (
                        id, video_exercise_id, sequence, content,
                        phonetic, vietnamese, start_timestamp, end_timestamp,
                        created_at, updated_at
                    )
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
                    """,
                    transcript_rows,
                )
                inserted_transcripts += len(transcript_rows)

        conn.commit()

    return {
        "categories": inserted_cats,
        "videos": inserted_videos,
        "transcripts": inserted_transcripts,
    }


def main() -> int:
    parser = argparse.ArgumentParser(description="Crawl Parroto dictation into EngFlex DB")
    parser.add_argument(
        "--per-category",
        type=int,
        default=20,
        help="Max videos per category (0 = unlimited)",
    )
    parser.add_argument("--concurrency", type=int, default=4, help="Concurrent Playwright tabs")
    parser.add_argument("--topics-cache", type=Path, default=TOPICS_CACHE_DEFAULT)
    parser.add_argument("--crawl-cache", type=Path, default=CACHE_DEFAULT)
    parser.add_argument("--refresh-topics", action="store_true")
    parser.add_argument("--import-only", action="store_true")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    if args.import_only:
        if not args.crawl_cache.exists():
            print(f"Crawl cache not found: {args.crawl_cache}", file=sys.stderr)
            return 1
        crawl_data = json.loads(args.crawl_cache.read_text(encoding="utf-8"))
    else:
        crawl_data = asyncio.run(
            crawl_parroto_async(
                per_category=args.per_category,
                topics_cache_path=args.topics_cache,
                crawl_cache_path=args.crawl_cache,
                refresh_topics=args.refresh_topics,
                concurrency=args.concurrency,
            )
        )

    summary = import_into_postgres(crawl_data, dry_run=args.dry_run)
    print(
        f"Done ({'dry-run' if args.dry_run else 'committed'}): "
        f"categories={summary['categories']}, videos={summary['videos']}, transcripts={summary['transcripts']}",
        flush=True,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
