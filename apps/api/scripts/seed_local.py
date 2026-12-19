"""Seed local EngFlex exam and story content into Postgres + MinIO.

Prerequisites:
  - `make migration-up` has run against apps/api/.env DATABASE_URL
  - `docker compose up -d postgres redis minio minio-init`

What it seeds:
  - TOEIC: complete Study4 preview packages found under docs/crawl/study4/tests
  - IELTS: apps/api/data/exams/gt-reading-1.json (General Training reading)
  - Stories: apps/api/data/stories/source_stories.json + translations_vi.json

The command is idempotent: existing exams/stories are skipped. Without
--apply it validates and prints the plan only.

Usage (from apps/api):
  make seed-local          # apply
  make seed-local-dry      # plan only

The TOEIC packages are large and live on the exam branch, not in this branch's
tree. If docs/crawl/study4/tests is empty, the script restores the packages it
finds on --exam-ref (default: origin/feat/exam/ielts) with `git archive`.
Packages whose media is missing are reported and skipped.
"""

import argparse
import asyncio
import hashlib
import json
import math
import os
import re
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path
from urllib.parse import urlparse

ROOT = Path(__file__).resolve().parents[3]
API_DIR = ROOT / "apps/api"
SCRIPTS_DIR = API_DIR / "scripts"
DATA_DIR = API_DIR / "data"
CRAWL_DIR = ROOT / "docs/crawl"
DEFAULT_EXAM_REF = "origin/feat/exam/ielts"
TOEIC_PACKAGE_IDS = ("6853", "6854", "6855", "6856", "6857", "6859", "6860")

TOEIC_CATEGORIES = {
    "toeic-lr-collection-1": {
        "slug": "toeic-lr-collection-1",
        "title": "TOEIC LR Collection 1",
        "type": "toeic",
        "sub_type": None,
    },
    "ets-2024": {
        "slug": "ets-2024",
        "title": "ETS 2024",
        "type": "toeic",
        "sub_type": None,
    },
}
TOEIC_CATEGORY = TOEIC_CATEGORIES["toeic-lr-collection-1"]


def toeic_category(slug: str) -> dict:
    try:
        return TOEIC_CATEGORIES[slug]
    except KeyError:
        raise ValueError(f"unknown TOEIC category: {slug!r}") from None


IELTS_CATEGORIES = {
    "academic": {
        "slug": "ielts-academic",
        "title": "IELTS Academic",
        "type": "ielts",
        "sub_type": "academic",
    },
    "general_training": {
        "slug": "ielts-general",
        "title": "IELTS General Training",
        "type": "ielts",
        "sub_type": "general_training",
    },
}
IELTS_CATEGORY = IELTS_CATEGORIES["general_training"]


def ielts_category(sub_type: str) -> dict:
    try:
        return IELTS_CATEGORIES[sub_type]
    except KeyError:
        raise ValueError(f"unknown IELTS subtype: {sub_type!r}") from None
IELTS_SEED = DATA_DIR / "exams" / "gt-reading-1.json"
STORY_SOURCE = DATA_DIR / "stories" / "source_stories.json"
STORY_TRANSLATIONS = DATA_DIR / "stories" / "translations_vi.json"


def load_env() -> None:
    from dotenv import load_dotenv

    load_dotenv(API_DIR / ".env")


def connect():
    import psycopg

    if os.getenv("DATABASE_URL"):
        return psycopg.connect(os.environ["DATABASE_URL"], autocommit=True)
    if os.getenv("DB_HOST") or os.getenv("DB_NAME"):
        return psycopg.connect(
            host=os.getenv("DB_HOST", "localhost"),
            port=os.getenv("DB_PORT", "5777"),
            user=os.getenv("DB_USER", "postgres"),
            password=os.getenv("DB_PASSWORD", "postgres"),
            dbname=os.getenv("DB_NAME", "engflex"),
            autocommit=True,
        )
    raise SystemExit("DATABASE_URL or DB_* is required")


def sha256_bytes(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def package_missing_assets(package_root: Path) -> list[str]:
    manifest_path = package_root / "database-named" / "source-manifest.json"
    if not manifest_path.is_file():
        return ["database-named/source-manifest.json"]
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    missing = []
    for asset in manifest.get("assets", []):
        local = asset.get("localPath")
        if not local or not (package_root / local).is_file():
            missing.append(local or asset.get("sha256", "?"))
    return missing


def normalize_run_files(package_root: Path) -> None:
    """Restore the CRLF bytes the preview hashes were computed against.

    The packages were generated on Windows and committed with .gitattributes
    eol=lf, so a fresh `git archive` yields LF run files whose SHA-256 no longer
    matches source-manifest.json. Convert only when the CRLF form matches.
    """

    manifest_path = package_root / "database-named" / "source-manifest.json"
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    run_id = manifest.get("runId")
    if not run_id:
        return
    run_dir = package_root / "runs" / run_id
    for filename, key in (
        ("export.json", "exportFileSha256"),
        ("audio-alignment.json", "alignmentFileSha256"),
    ):
        path = run_dir / filename
        data = path.read_bytes()
        if sha256_bytes(data) == manifest[key]:
            continue
        crlf = data.replace(b"\r\n", b"\n").replace(b"\n", b"\r\n")
        if sha256_bytes(crlf) != manifest[key]:
            raise ValueError(f"{path}: bytes match neither the recorded hash nor its CRLF form")
        path.write_bytes(crlf)


def ref_exists(ref: str) -> bool:
    result = subprocess.run(
        ["git", "rev-parse", "--verify", ref],
        cwd=ROOT,
        capture_output=True,
        text=True,
        check=False,
    )
    return result.returncode == 0


def ensure_ref(ref: str) -> None:
    if ref_exists(ref):
        return
    if ref.startswith("origin/"):
        subprocess.run(
            ["git", "fetch", "origin", ref.removeprefix("origin/")],
            cwd=ROOT,
            check=True,
        )
    if not ref_exists(ref):
        raise SystemExit(
            f"exam source ref {ref!r} is unavailable; fetch it or pass --exam-ref"
        )


def restore_exam_sources(ref: str) -> None:
    tests_dir = CRAWL_DIR / "study4" / "tests"
    present = {
        path.name
        for path in tests_dir.glob("*")
        if (path / "database-named" / "source-manifest.json").is_file()
    }
    candidates = list(TOEIC_PACKAGE_IDS)
    missing = [value for value in candidates if value not in present]
    if missing:
        ensure_ref(ref)
        paths = []
        for test_id in missing:
            result = subprocess.run(
                [
                    "git",
                    "ls-tree",
                    "-r",
                    "--name-only",
                    ref,
                    "--",
                    f"docs/crawl/study4/tests/{test_id}",
                ],
                cwd=ROOT,
                capture_output=True,
                text=True,
                check=False,
            )
            if result.returncode == 0 and result.stdout.strip():
                paths.append(f"docs/crawl/study4/tests/{test_id}")
        if not paths:
            print(f"exam sources: none of {', '.join(missing)} exist on {ref}")
        else:
            print(f"exam sources: restoring {len(paths)} package(s) from {ref}")
            with tempfile.NamedTemporaryFile(suffix=".tar") as archive:
                subprocess.run(
                    ["git", "archive", "-o", archive.name, ref, *paths],
                    cwd=ROOT,
                    check=True,
                )
                with tarfile.open(archive.name) as tar:
                    tar.extractall(ROOT)

    # Packages restored with git may have LF run files while the preview hashes
    # were recorded on CRLF bytes; normalize before the importer checks them.
    for path in tests_dir.glob("*"):
        if (path / "database-named" / "source-manifest.json").is_file():
            normalize_run_files(path)


def discover_toeic_packages() -> tuple[list[dict], list[tuple[str, list[str]]]]:
    tests_dir = CRAWL_DIR / "study4" / "tests"
    packages = []
    skipped = []
    for root in sorted(tests_dir.glob("*")):
        content_path = root / "database-named" / "preview" / "content.json"
        if not content_path.is_file():
            continue
        content = json.loads(content_path.read_text(encoding="utf-8"))
        missing = package_missing_assets(root)
        package = {
            "id": root.name,
            "slug": f"toeic-lr-collection-1-test-{content['testNumber']}",
            "source_key": content["testId"],
            "test_number": content["testNumber"],
            "root": root,
            "missing": missing,
        }
        if missing:
            skipped.append((root.name, missing))
        else:
            packages.append(package)
    return packages, skipped


def ensure_category(conn, category: dict, apply: bool) -> str | None:
    expected = (category["title"], category["type"], category["sub_type"])
    row = conn.execute(
        "SELECT title, type, sub_type, id FROM exam_categories WHERE slug = %s",
        (category["slug"],),
    ).fetchone()
    if row is not None:
        if row[:3] != expected:
            raise SystemExit(
                f"exam_categories/{category['slug']} is {row[:3]!r}, expected {expected!r}; refusing to overwrite"
            )
        return row[3]
    if not apply:
        print(f"exam category: would create {category['slug']}")
        return None
    conn.execute(
        """
        INSERT INTO exam_categories (slug, title, type, sub_type)
        VALUES (%s, %s, %s, %s)
        ON CONFLICT (slug) DO NOTHING
        """,
        (category["slug"], category["title"], category["type"], category["sub_type"]),
    )
    row = conn.execute(
        "SELECT title, type, sub_type, id FROM exam_categories WHERE slug = %s",
        (category["slug"],),
    ).fetchone()
    if row is None or row[:3] != expected:
        raise SystemExit(
            f"exam_categories/{category['slug']} is {row[:3] if row else None!r}, expected {expected!r}; refusing to overwrite"
        )
    return row[3]


def preflight(conn, apply: bool) -> None:
    required = ("exam_categories", "exam_tests", "stories", "story_sentences")
    for table in required:
        if not conn.execute("SELECT to_regclass(%s)", (f"public.{table}",)).fetchone()[0]:
            raise SystemExit(f"missing table {table!r}; run `make migration-up` first")

    from toeic_storage import minio_client

    client = minio_client()
    if apply:
        from apply_media_policies import apply_all
        apply_all(client, "engflex-seed")
    else:
        print("minio: would apply media policies")

    counts = conn.execute(
        """
        SELECT
          (SELECT count(*) FROM exam_tests),
          (SELECT count(*) FROM stories),
          (SELECT count(*) FROM video_exercises)
        """
    ).fetchone()
    print(
        f"preflight: exam_tests={counts[0]}, stories={counts[1]}, video_exercises={counts[2]}"
    )


def run_study4_import(test_ids: list[str]) -> None:
    command = [
        sys.executable,
        str(SCRIPTS_DIR / "import_study4_previews.py"),
        "--test-ids",
        *test_ids,
        "--allow-unreviewed",
        "--apply",
    ]
    subprocess.run(command, cwd=ROOT, check=True)


def seed_ielts(
    conn, apply: bool, seed_path: Path = IELTS_SEED, *, source_key: str | None = None
) -> None:
    if not seed_path.is_file():
        print(f"ielts: seed missing at {seed_path}")
        return
    content = json.loads(seed_path.read_text(encoding="utf-8"))
    slug = content["testId"]
    category = ielts_category(content["subType"])
    source_key = source_key or (
        "seed_gt-reading-1" if seed_path == IELTS_SEED else f"seed_ielts_{slug}"
    )
    existing = conn.execute(
        """
        SELECT t.id, t.slug, t.source_key, t.content, t.status, t.origin,
               c.slug, t.title, t.skill, t.sub_type
        FROM exam_tests t
        JOIN exam_categories c ON c.id = t.category_id
        WHERE t.slug = %s OR t.source_key = %s
        """,
        (slug, source_key),
    ).fetchall()
    if existing:
        if len(existing) != 1:
            raise SystemExit(f"ielts: {slug} exists multiple times; refusing to overwrite")
        (
            existing_id,
            existing_slug,
            existing_source_key,
            existing_content,
            status,
            origin,
            category_slug,
            _title,
            _skill,
            _sub_type,
        ) = existing[0]
        same_content = existing_content == content
        if (
            same_content
            and existing_slug == slug
            and existing_source_key == source_key
            and status == "published"
            and category_slug == category["slug"]
        ):
            print(f"ielts: {slug} already present")
            return
        seed_owned = (
            existing_slug == slug
            and origin == "import"
            and str(existing_source_key).startswith("seed_")
        )
        if not same_content and not seed_owned:
            raise SystemExit(
                f"ielts: {slug} exists with different content; refusing to overwrite"
            )
        if apply:
            validate_ielts_content(content)
            from psycopg.types.json import Jsonb

            category_id = ensure_category(conn, category, True)
            with conn.transaction():
                conn.execute(
                    """
                    UPDATE exam_tests
                    SET category_id = %s, source_key = %s, title = %s, content = %s,
                        skill = %s, sub_type = %s, status = 'published', origin = 'import'
                    WHERE id = %s
                    """,
                    (
                        category_id,
                        source_key,
                        content["title"],
                        Jsonb(content),
                        content["skill"],
                        content["subType"],
                        existing_id,
                    ),
                )
            print(f"ielts: updated {slug}")
        else:
            print(f"ielts: would update {slug} (40 questions)")
        return

    validate_ielts_content(content)
    if not apply:
        print(f"ielts: would import {slug} (40 questions)")
        return

    from psycopg.types.json import Jsonb

    category_id = ensure_category(conn, category, True)
    with conn.transaction():
        conn.execute(
            """
            INSERT INTO exam_tests (
                category_id, source_key, slug, title, content, skill, sub_type, status
            ) VALUES (%s, %s, %s, %s, %s, %s, %s, 'published')
            """,
            (
                category_id,
                source_key,
                slug,
                content["title"],
                Jsonb(content),
                content["skill"],
                content["subType"],
            ),
        )
    print(f"ielts: imported {slug}")


def validate_ielts_content(content: dict) -> None:
    subprocess.run(
        ["go", "run", "./cmd/validate-ielts"],
        cwd=API_DIR,
        input=json.dumps(content).encode(),
        check=True,
    )


def validate_toeic_content(content: dict) -> None:
    subprocess.run(
        ["go", "run", "./cmd/validate-toeic"],
        cwd=API_DIR,
        input=json.dumps(content).encode(),
        check=True,
    )


def seed_toeic(
    conn, apply: bool, seed_path: Path, *, source_key: str | None = None
) -> None:
    if not seed_path.is_file():
        print(f"toeic: seed missing at {seed_path}")
        return
    parts = seed_path.resolve().parts
    if len(parts) < 4 or parts[-1] != "content.json" or parts[-4] != "toeic":
        raise ValueError(f"toeic: invalid seed path {seed_path}")
    category_slug, slug = parts[-3], parts[-2]
    if not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", slug):
        raise ValueError(f"toeic: invalid slug {slug!r}")
    category = toeic_category(category_slug)
    content = json.loads(seed_path.read_text(encoding="utf-8"))
    source_key = source_key or content["testId"]
    existing = conn.execute(
        """
        SELECT t.id, t.slug, t.source_key, t.content, t.status, t.origin,
               c.slug, t.title, t.skill, t.sub_type
        FROM exam_tests t
        JOIN exam_categories c ON c.id = t.category_id
        WHERE t.slug = %s OR t.source_key = %s
        """,
        (slug, source_key),
    ).fetchall()
    if existing:
        if len(existing) != 1:
            raise SystemExit(f"toeic: {slug} exists multiple times; refusing to overwrite")
        (
            existing_id,
            existing_slug,
            existing_source_key,
            existing_content,
            status,
            origin,
            existing_category_slug,
            _title,
            _skill,
            _sub_type,
        ) = existing[0]
        same_content = existing_content == content
        if (
            same_content
            and existing_slug == slug
            and existing_source_key == source_key
            and status == "published"
            and existing_category_slug == category["slug"]
        ):
            print(f"toeic: {slug} already present")
            return
        seed_owned = (
            existing_slug == slug
            and origin == "import"
            and existing_source_key == source_key
        )
        if not same_content and not seed_owned:
            raise SystemExit(
                f"toeic: {slug} exists with different content; refusing to overwrite"
            )
        if apply:
            validate_toeic_content(content)
            from psycopg.types.json import Jsonb

            category_id = ensure_category(conn, category, True)
            with conn.transaction():
                conn.execute(
                    """
                    UPDATE exam_tests
                    SET category_id = %s, source_key = %s, title = %s, content = %s,
                        status = 'published', origin = 'import'
                    WHERE id = %s
                    """,
                    (
                        category_id,
                        source_key,
                        content["title"],
                        Jsonb(content),
                        existing_id,
                    ),
                )
            print(f"toeic: updated {slug}")
        else:
            print(f"toeic: would update {slug} (200 questions)")
        return

    validate_toeic_content(content)
    if not apply:
        print(f"toeic: would import {slug} (200 questions)")
        return

    from psycopg.types.json import Jsonb

    category_id = ensure_category(conn, category, True)
    with conn.transaction():
        conn.execute(
            """
            INSERT INTO exam_tests (
                category_id, source_key, slug, title, content, status
            ) VALUES (%s, %s, %s, %s, %s, 'published')
            """,
            (
                category_id,
                source_key,
                slug,
                content["title"],
                Jsonb(content),
            ),
        )
    print(f"toeic: imported {slug}")


def seed_exams(conn, apply: bool, exam_ref: str) -> None:
    restore_exam_sources(exam_ref)
    ensure_category(conn, TOEIC_CATEGORY, apply)
    ensure_category(conn, IELTS_CATEGORY, apply)

    packages, skipped = discover_toeic_packages()
    for test_id, missing in skipped:
        print(f"toeic: skip {test_id} — missing {len(missing)} asset(s): {', '.join(missing)}")

    existing_source = {
        row[0] for row in conn.execute("SELECT source_key FROM exam_tests").fetchall()
    }
    existing_slug = {
        row[0] for row in conn.execute("SELECT slug FROM exam_tests").fetchall()
    }
    pending = [
        package
        for package in packages
        if package["source_key"] not in existing_source
        and package["slug"] not in existing_slug
    ]
    for package in packages:
        if package not in pending:
            print(f"toeic: {package['slug']} already present")
    if pending:
        if apply:
            print(
                f"toeic: importing {len(pending)} package(s): "
                + ", ".join(package["id"] for package in pending)
            )
            run_study4_import([package["id"] for package in pending])
        else:
            for package in pending:
                print(
                    f"toeic: would import {package['id']} -> {package['slug']} "
                    f"(test {package['test_number']}, 200 questions)"
                )

    seed_ielts(conn, apply)


def extension_for(url: str) -> str:
    suffix = Path(urlparse(url).path).suffix.lower()
    return suffix if suffix in {".jpg", ".jpeg", ".png", ".webp"} else ".jpg"


def download_image(session, url: str, path: Path) -> None:
    response = session.get(url, timeout=60)
    response.raise_for_status()
    content_type = response.headers.get("content-type", "")
    if "text/html" in content_type:
        raise ValueError(f"not an image: {url} ({content_type})")
    path.write_bytes(response.content)


def local_image(
    session, url: str | None, name: str, package: Path, cache: dict[str, str]
) -> str | None:
    if not url:
        return None
    if url not in cache:
        filename = f"{name}{extension_for(url)}"
        download_image(session, url, package / filename)
        cache[url] = filename
    return cache[url]


def validate_story_inputs(sources: list[dict], translations: dict) -> None:
    source_slugs = {story["slug"] for story in sources}
    translation_slugs = set(translations)
    missing = source_slugs - translation_slugs
    extra = translation_slugs - source_slugs
    if missing:
        raise SystemExit(
            f"stories: missing Vietnamese translations for {', '.join(sorted(missing))}"
        )
    if extra:
        raise SystemExit(
            f"stories: translations have unknown slugs {', '.join(sorted(extra))}"
        )
    for story in sources:
        translated = translations[story["slug"]]
        if len(translated["sentences"]) != len(story["sentences"]):
            raise SystemExit(
                f"stories: {story['slug']} has {len(story['sentences'])} sentences "
                f"but {len(translated['sentences'])} translations"
            )
        if not translated.get("title", "").strip():
            raise SystemExit(f"stories: {story['slug']} has an empty Vietnamese title")


async def seed_stories(conn, apply: bool, voice: str) -> None:
    import requests
    from publish_story import build_package, publish_package
    from seed_stories import LEVEL_MAP, synthesize_story_audio

    sources = json.loads(STORY_SOURCE.read_text(encoding="utf-8"))
    translations = json.loads(STORY_TRANSLATIONS.read_text(encoding="utf-8"))
    validate_story_inputs(sources, translations)

    existing = {
        row[0] for row in conn.execute("SELECT slug FROM stories").fetchall()
    }
    pending = [story for story in sources if story["slug"] not in existing]
    for story in sources:
        if story["slug"] in existing:
            print(f"stories: {story['slug']} already present")
    if not pending:
        return
    if not apply:
        for story in pending:
            print(
                f"stories: would seed {story['slug']} "
                f"({len(story['sentences'])} sentences, {story.get('level', '1')})"
            )
        return

    session = requests.Session()
    for story in pending:
        slug = story["slug"]
        translated = translations[slug]
        raw_sentences = story["sentences"]
        english = [s["text"] if isinstance(s, dict) else s for s in raw_sentences]
        image_urls = [
            s.get("image_url") if isinstance(s, dict) else None for s in raw_sentences
        ]

        print(f"stories: [{slug}] synthesizing {len(english)} sentences...")
        mp3, records = await synthesize_story_audio(english, voice)

        with tempfile.TemporaryDirectory(prefix=f"engflex-{slug}-") as directory:
            package = Path(directory)
            (package / "narration.mp3").write_bytes(mp3)
            downloaded: dict[str, str] = {}

            thumbnail = local_image(
                session, story.get("thumbnail_url"), "cover", package, downloaded
            )
            sentences = []
            for index, (record, image_url) in enumerate(zip(records, image_urls), start=1):
                sentences.append(
                    {
                        "sequence": index,
                        "englishText": record["english_text"],
                        "vietnameseText": translated["sentences"][index - 1],
                        "imageUrl": local_image(
                            session,
                            image_url,
                            f"scene-{index:02d}",
                            package,
                            downloaded,
                        ),
                        "startTimestamp": record["start_timestamp"],
                        "endTimestamp": record["end_timestamp"],
                    }
                )

            manifest = {
                "slug": slug,
                "title": story["title"],
                "titleVietnamese": translated["title"],
                "cefrLevel": LEVEL_MAP.get(str(story.get("level", "1")), "A1"),
                "topic": story.get("topic", "general"),
                "thumbnailUrl": thumbnail,
                "audioUrl": "narration.mp3",
                "duration": records[-1]["end_timestamp"] if records else 0,
                "sentences": sentences,
            }
            manifest_path = package / "manifest.json"
            manifest_path.write_text(
                json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf-8"
            )

            key, payload, assets = build_package(manifest_path)
            published = json.loads(payload)
            publish_package(key, payload, assets)

            with conn.transaction():
                story_id = conn.execute(
                    """
                    INSERT INTO stories (
                        slug, title, title_vietnamese, cefr_level, topic,
                        thumbnail_url, audio_url, duration, status
                    ) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, 'published')
                    RETURNING id
                    """,
                    (
                        published["slug"],
                        published["title"],
                        published.get("titleVietnamese"),
                        published.get("cefrLevel"),
                        published.get("topic", "general"),
                        published.get("thumbnailUrl"),
                        published["audioUrl"],
                        published["duration"],
                    ),
                ).fetchone()[0]
                for sentence in published["sentences"]:
                    conn.execute(
                        """
                        INSERT INTO story_sentences (
                            story_id, sequence, english_text, vietnamese_text,
                            image_url, start_timestamp, end_timestamp
                        ) VALUES (%s, %s, %s, %s, %s, %s, %s)
                        """,
                        (
                            story_id,
                            sentence["sequence"],
                            sentence["englishText"],
                            sentence.get("vietnameseText", ""),
                            sentence.get("imageUrl"),
                            sentence["startTimestamp"],
                            sentence["endTimestamp"],
                        ),
                    )
        print(f"stories: seeded {slug} -> {story_id}")


def published_story_rows(published: dict) -> tuple[dict, list[dict]]:
    if not isinstance(published, dict):
        raise ValueError("published story must be an object")
    slug = published.get("slug")
    title = published.get("title")
    if not isinstance(slug, str) or not slug.strip():
        raise ValueError("published story needs slug")
    if not isinstance(title, str) or not title.strip():
        raise ValueError("published story needs title")
    sentences = published.get("sentences")
    if not isinstance(sentences, list) or not sentences:
        raise ValueError("published story needs at least one sentence")
    duration = published.get("duration")
    if (
        isinstance(duration, bool)
        or not isinstance(duration, (int, float))
        or not math.isfinite(duration)
        or duration <= 0
    ):
        raise ValueError("published story needs a positive duration")
    audio_url = published.get("audioUrl")
    if not isinstance(audio_url, str) or not audio_url:
        raise ValueError("published story needs audioUrl")
    story = {
        "slug": slug.strip(),
        "title": title.strip(),
        "title_vietnamese": published.get("titleVietnamese"),
        "cefr_level": published.get("cefrLevel"),
        "topic": published.get("topic", "general"),
        "thumbnail_url": published.get("thumbnailUrl"),
        "audio_url": audio_url,
        "duration": duration,
        "status": "published",
    }
    rows = []
    for index, sentence in enumerate(sentences, start=1):
        if not isinstance(sentence, dict):
            raise ValueError(f"published story sentence {index} must be an object")
        english_text = sentence.get("englishText")
        if not isinstance(english_text, str) or not english_text:
            raise ValueError(f"published story sentence {index} needs englishText")
        start = sentence.get("startTimestamp")
        end = sentence.get("endTimestamp")
        for name, value in (("startTimestamp", start), ("endTimestamp", end)):
            if (
                isinstance(value, bool)
                or not isinstance(value, (int, float))
                or not math.isfinite(value)
            ):
                raise ValueError(f"published story sentence {index} needs numeric {name}")
        if end <= start:
            raise ValueError(f"published story sentence {index} needs endTimestamp > startTimestamp")
        rows.append(
            {
                "sequence": index,
                "english_text": english_text,
                "vietnamese_text": sentence.get("vietnameseText", "") or "",
                "image_url": sentence.get("imageUrl"),
                "start_timestamp": start,
                "end_timestamp": end,
            }
        )
    return story, rows


def seed_story_from_published(conn, story_json_path: Path, apply: bool) -> str | None:
    published = json.loads(story_json_path.read_text(encoding="utf-8"))
    story, sentences = published_story_rows(published)
    existing = conn.execute(
        """
        SELECT id, audio_url, duration, title,
               (SELECT count(*) FROM story_sentences WHERE story_id = stories.id)
        FROM stories WHERE slug = %s
        """,
        (story["slug"],),
    ).fetchone()
    if existing is not None:
        same = (
            existing[1] == story["audio_url"]
            and abs(existing[2] - story["duration"]) < 0.01
            and existing[3] == story["title"]
            and existing[4] == len(sentences)
        )
        if same:
            print(f"stories: {story['slug']} already present")
            return str(existing[0])
        raise SystemExit(f"stories: {story['slug']} exists with different content; refusing to overwrite")
    if not apply:
        print(f"stories: would import {story['slug']}")
        return None
    with conn.transaction():
        story_id = conn.execute(
            """
            INSERT INTO stories (
                slug, title, title_vietnamese, cefr_level, topic,
                thumbnail_url, audio_url, duration, status
            ) VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)
            RETURNING id
            """,
            (
                story["slug"], story["title"], story["title_vietnamese"], story["cefr_level"],
                story["topic"], story["thumbnail_url"], story["audio_url"], story["duration"], story["status"],
            ),
        ).fetchone()[0]
        for row in sentences:
            conn.execute(
                """
                INSERT INTO story_sentences (
                    story_id, sequence, english_text, vietnamese_text,
                    image_url, start_timestamp, end_timestamp
                ) VALUES (%s, %s, %s, %s, %s, %s, %s)
                """,
                (
                    story_id, row["sequence"], row["english_text"], row["vietnamese_text"],
                    row["image_url"], row["start_timestamp"], row["end_timestamp"],
                ),
            )
    print(f"stories: imported {story['slug']} -> {story_id}")
    return str(story_id)


def print_summary(conn) -> None:
    counts = conn.execute(
        """
        SELECT
          (SELECT count(*) FROM exam_tests),
          (SELECT count(*) FROM stories),
          (SELECT count(*) FROM story_sentences),
          (SELECT count(*) FROM video_exercises)
        """
    ).fetchone()
    print(
        "summary: exam_tests={}, stories={}, story_sentences={}, video_exercises={}".format(
            *counts
        )
    )


def main() -> None:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(line_buffering=True)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true", help="write DB and MinIO")
    parser.add_argument(
        "--only",
        choices=("all", "exams", "stories"),
        default="all",
        help="limit the seed run",
    )
    parser.add_argument(
        "--exam-ref",
        default=DEFAULT_EXAM_REF,
        help="git ref holding docs/crawl/study4 exam packages",
    )
    parser.add_argument(
        "--story-voice",
        default="en-US-AriaNeural",
        help="edge-tts voice for story narration",
    )
    args = parser.parse_args()

    load_env()
    conn = connect()
    try:
        preflight(conn, args.apply)
        if args.only in ("all", "exams"):
            seed_exams(conn, args.apply, args.exam_ref)
        if args.only in ("all", "stories"):
            asyncio.run(seed_stories(conn, args.apply, args.story_voice))
        print_summary(conn)
    finally:
        conn.close()


if __name__ == "__main__":
    main()
