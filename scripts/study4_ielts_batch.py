# /// script
# requires-python = ">=3.11"
# dependencies = ["mcp>=1.20,<2", "python-dotenv>=1,<2", "httpx>=0.28,<1", "pillow>=11,<13", "mutagen>=1.47,<2", "minio>=7.2,<8", "psycopg[binary]>=3.2,<4"]
# ///
"""Multi-worker Playwright MCP IELTS crawler, validator, MinIO publisher, and DB importer.

Connects to an authenticated Study4 browser session via Playwright MCP (Chrome extension
or HTTP MCP server), discovers IELTS Listening/Reading tests across /tests/ielts/,
exports full exams concurrently across N workers (using /results/.../details/ when
present or merging /practice/ + /solutions/ by data-qid without automating login or
submission), downloads and verifies media concurrently, publishes to MinIO, and
imports verified tests into PostgreSQL.
"""

import argparse
import asyncio
import hashlib
import json
import os
import re
import sys
import tempfile
import traceback
from contextlib import AsyncExitStack
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import urlsplit

from dotenv import load_dotenv

ROOT = Path(__file__).resolve().parents[1]
SCRIPTS_DIR = ROOT / "scripts"
API_SCRIPTS_DIR = ROOT / "apps" / "api" / "scripts"
for path in (SCRIPTS_DIR, API_SCRIPTS_DIR):
    if str(path) not in sys.path:
        sys.path.insert(0, str(path))

from study4_ielts_source import source_skill, source_sub_type, validate_ielts_export
from study4_mcp_export import (
    check_tool_result,
    compute_asset_names,
    media_format,
    redact_secrets,
    save_json,
)

DISCOVER_PAGE_JS = r"""async (page) => {
  if (!['study4.com', 'www.study4.com'].includes(location.hostname)) {
    throw new Error('Select a study4.com tab before discovering IELTS tests.');
  }
  const url = `${location.origin}/tests/ielts/?page=${page}`;
  const resp = await fetch(url, { credentials: 'same-origin' });
  const html = await resp.text();
  if (resp.status === 403 || /cf-turnstile|just a moment|verify you are human/i.test(html)) {
    return { blocked: 'captcha', status: resp.status, url };
  }
  if (/\/login\b/i.test(resp.url)) {
    return { blocked: 'auth', status: resp.status, url: resp.url };
  }
  if (!resp.ok) {
    return { error: `HTTP ${resp.status} for ${url}`, status: resp.status, url };
  }
  const doc = new DOMParser().parseFromString(html, 'text/html');
  const seen = new Set();
  const tests = [];
  for (const a of doc.querySelectorAll('a[href]')) {
    const parsed = new URL(a.getAttribute('href'), location.origin);
    const m = parsed.pathname.match(/^\/tests\/(\d+)\/([^/]+)\/?$/);
    if (!m) continue;
    const testId = m[1];
    if (seen.has(testId)) continue;
    let card = a.closest('.testitem-wrapper, .card, article, li');
    if (!card) {
      let cur = a.parentElement;
      while (cur && cur !== doc.body) {
        const links = new Set([...cur.querySelectorAll('a[href*="/tests/"]')].map(x => {
          const mm = new URL(x.getAttribute('href'), location.origin).pathname.match(/^\/tests\/(\d+)\//);
          return mm ? mm[1] : null;
        }).filter(Boolean));
        if (links.size === 1 && cur.querySelectorAll('.tag, h2, h3, h4, .testitem-title').length) {
          card = cur;
        }
        if (links.size > 1) break;
        cur = cur.parentElement;
      }
    }
    const tags = card
      ? [...card.querySelectorAll('.tag, .badge')].map(t => t.textContent.replace(/\s+/g, ' ').trim()).filter(Boolean)
      : [];
    const titleEl = card ? card.querySelector('h2, h3, h4, .testitem-title, .card-title') : null;
    const title = (titleEl ? titleEl.textContent : a.textContent).replace(/\s+/g, ' ').trim();
    seen.add(testId);
    tests.push({
      id: testId,
      slug: m[2],
      url: `${location.origin}/tests/${testId}/${m[2]}/`,
      title,
      tags,
    });
  }
  let maxPage = page;
  for (const a of doc.querySelectorAll('.pagination a[href], a.page-link[href]')) {
    const href = a.getAttribute('href') || '';
    const pm = href.match(/[?&]page=(\d+)/);
    if (pm) maxPage = Math.max(maxPage, Number(pm[1]));
  }
  return { page, maxPage, tests, blocked: null };
}"""

START_CRAWL_POOL_JS = r"""(items, concurrency) => {
  if (!['study4.com', 'www.study4.com'].includes(location.hostname)) {
    throw new Error('Select a study4.com tab before crawling.');
  }
  const skip = 'script,style,noscript,iframe,nav,header,footer,textarea,' +
    'input[type="hidden"],input[type="password"],input[type="email"],' +
    '#test-comments,.test-comments-wrapper,[contenteditable="true"]';

  function walkContent(roots, baseHref) {
    const assets = new Map();
    function asset(value, kind) {
      if (!value) return null;
      const url = new URL(value, baseHref);
      if (!['https:', 'http:', 'blob:'].includes(url.protocol)) return null;
      const key = url.href;
      if (!assets.has(key)) assets.set(key, { id: 'asset-' + (assets.size + 1), kind, url: key });
      return assets.get(key).id;
    }
    function walk(node) {
      if (node.nodeType === Node.TEXT_NODE) {
        const text = node.textContent.replace(/\s+/g, ' ').trim();
        return text ? { text } : null;
      }
      if (node.nodeType !== Node.ELEMENT_NODE || node.matches(skip)) return null;
      const tag = node.tagName.toLowerCase();
      const out = { tag };
      if (node.id) out.id = node.id;
      if (typeof node.className === 'string' && node.className) out.class = node.className;
      if (node.getAttribute('role')) out.role = node.getAttribute('role');
      for (const attr of ['colspan', 'rowspan']) {
        if (node.hasAttribute(attr)) out[attr] = node.getAttribute(attr);
      }
      if (tag === 'br') return out;
      if (tag === 'img') {
        out.alt = node.alt || '';
        out.asset = asset(node.currentSrc || node.getAttribute('src') || node.getAttribute('data-src'), 'image');
      }
      if (['audio', 'video', 'source'].includes(tag)) {
        out.asset = asset(
          node.currentSrc || node.getAttribute('src'),
          tag === 'source' ? node.parentElement.tagName.toLowerCase() : tag
        );
      }
      if (tag === 'input') {
        if (!['radio', 'checkbox'].includes(node.type)) return null;
        out.type = node.type;
        out.value = node.value;
        out.labels = [...(node.labels || [])].map(label => label.textContent.trim());
      }
      if (tag === 'a') {
        const raw = node.getAttribute('href');
        if (raw) {
          const url = new URL(raw, baseHref);
          if (url.origin === location.origin && url.pathname.startsWith('/tests/')) {
            out.href = url.origin + url.pathname + url.search + url.hash;
          }
        }
      }
      const children = [...node.childNodes].map(walk).filter(Boolean);
      if (children.length) out.children = children;
      return children.length || out.asset || tag === 'input' ? out : null;
    }
    return {
      content: roots.map(walk).filter(Boolean),
      assets: [...assets.values()],
    };
  }

  function checkBlock(resp, html) {
    if (resp.status === 403 || /cf-turnstile|just a moment|verify you are human|g-recaptcha|hcaptcha/i.test(html)) {
      return 'captcha';
    }
    if (/\/login\b/i.test(resp.url)) return 'auth';
    return null;
  }

  async function fetchDoc(url) {
    let lastErr = null;
    for (let attempt = 1; attempt <= 3; attempt++) {
      const resp = await fetch(url, { credentials: 'same-origin' });
      const html = await resp.text();
      const blocked = checkBlock(resp, html);
      if (blocked) return { blocked, url: resp.url, status: resp.status };
      if (resp.status === 429 || resp.status >= 500) {
        lastErr = `HTTP ${resp.status} for ${url}`;
        await new Promise(r => setTimeout(r, 1200 * attempt));
        continue;
      }
      if (!resp.ok) throw new Error(`HTTP ${resp.status} for ${url}`);
      return { doc: new DOMParser().parseFromString(html, 'text/html'), url: resp.url };
    }
    throw new Error(lastErr || `Failed fetching ${url}`);
  }

  function mergePracticeAndSolutions(practiceDoc, solutionsDoc, item) {
    const solParts = [...solutionsDoc.querySelectorAll('.test-questions-wrapper')];
    const pracParts = [...practiceDoc.querySelectorAll('.test-questions-wrapper')];
    const byQid = new Map();
    for (const qWrapper of solutionsDoc.querySelectorAll('.question-wrapper[data-qid]')) {
      const qid = qWrapper.getAttribute('data-qid');
      const ans = [...qWrapper.querySelectorAll('.text-success')]
        .find(n => n.textContent.trim().startsWith('Đáp án đúng:'));
      const itemWrap = qWrapper.closest('.question-item-wrapper');
      const expl = itemWrap ? itemWrap.querySelector('.question-explanation-wrapper') : null;
      byQid.set(qid, { ans, expl });
    }
    for (let i = 0; i < pracParts.length; i++) {
      const pPart = pracParts[i];
      const sPart = solParts[i];
      if (sPart) {
        const transcript = sPart.querySelector('.context-transcript');
        if (transcript && !pPart.querySelector('.context-transcript')) {
          const outerCtx = [...pPart.querySelectorAll('.context-wrapper')]
            .find(w => !w.closest('.question-group-wrapper') && (w.querySelector('.context-audio') || w.children.length));
          if (outerCtx) {
            outerCtx.appendChild(practiceDoc.importNode(transcript, true));
          } else {
            const setWrap = pPart.querySelector('.question-set-wrapper') || pPart;
            setWrap.insertBefore(practiceDoc.importNode(transcript, true), setWrap.firstChild);
          }
        }
      }
      for (const qWrapper of pPart.querySelectorAll('.question-wrapper[data-qid]')) {
        const qid = qWrapper.getAttribute('data-qid');
        const sol = byQid.get(qid);
        if (!sol) continue;
        if (sol.ans) {
          const qContent = qWrapper.querySelector('.question-content') || qWrapper;
          qContent.appendChild(practiceDoc.importNode(sol.ans, true));
        }
        const itemWrap = qWrapper.closest('.question-item-wrapper');
        if (sol.expl && itemWrap && !itemWrap.querySelector('.question-explanation-wrapper')) {
          itemWrap.appendChild(practiceDoc.importNode(sol.expl, true));
        }
      }
    }
    const roots = [...practiceDoc.querySelectorAll('.test-content')];
    if (!roots.length) throw new Error('No .test-content found in practice page');
    const walked = walkContent(roots, item.practiceUrl);
    const counts = {
      parts: roots.reduce((n, r) => n + r.querySelectorAll('.test-questions-wrapper').length, 0),
      questions: roots.reduce((n, r) => n + r.querySelectorAll('.question-wrapper').length, 0),
      explanation_blocks: roots.reduce((n, r) => n + r.querySelectorAll('.question-explanation-wrapper').length, 0),
      transcript_blocks: roots.reduce((n, r) => n + r.querySelectorAll('.context-transcript').length, 0),
    };
    const titleEl = practiceDoc.querySelector('title');
    return {
      schema_version: 1,
      source: {
        url: item.solutionsUrl,
        title: (titleEl && titleEl.textContent.trim()) || item.title,
        skill: item.skill,
        sub_type: item.sub_type,
        tags: item.tags,
      },
      selector: '.test-content',
      page_kind: counts.questions ? 'exam' : 'unclassified',
      complete_exam_verified: false,
      counts,
      parts: null,
      content: walked.content,
      assets: walked.assets,
      notes: ['Merged practice + solutions DOM export via Playwright MCP multi-worker pool.'],
    };
  }

  async function processOne(item) {
    const landing = await fetchDoc(item.url);
    if (landing.blocked) return { testId: item.id, status: 'blocked', blocked: landing.blocked, url: landing.url };
    const doc = landing.doc;
    const detailsLink = [...doc.querySelectorAll('a[href]')].find(a =>
      /\/tests\/\d+\/[^/]+\/results\/\d+\/details\/?$/.test(new URL(a.getAttribute('href'), item.url).pathname)
    );
    if (detailsLink) {
      const detailsUrl = new URL(detailsLink.getAttribute('href'), item.url).href;
      const detailsRes = await fetchDoc(detailsUrl);
      if (detailsRes.blocked) return { testId: item.id, status: 'blocked', blocked: detailsRes.blocked, url: detailsRes.url };
      const roots = [...detailsRes.doc.querySelectorAll('.test-content')];
      if (roots.length) {
        const walked = walkContent(roots, detailsUrl);
        const counts = {
          parts: roots.reduce((n, r) => n + r.querySelectorAll('.test-questions-wrapper').length, 0),
          questions: roots.reduce((n, r) => n + r.querySelectorAll('.question-wrapper').length, 0),
          explanation_blocks: roots.reduce((n, r) => n + r.querySelectorAll('.question-explanation-wrapper').length, 0),
          transcript_blocks: roots.reduce((n, r) => n + r.querySelectorAll('.context-transcript').length, 0),
        };
        const titleEl = detailsRes.doc.querySelector('title');
        return {
          testId: item.id,
          status: 'ok',
          mode: 'results-details',
          data: {
            schema_version: 1,
            source: {
              url: detailsUrl,
              title: (titleEl && titleEl.textContent.trim()) || item.title,
              skill: item.skill,
              sub_type: item.sub_type,
              tags: item.tags,
            },
            selector: '.test-content',
            page_kind: counts.questions ? 'exam' : 'unclassified',
            complete_exam_verified: false,
            counts,
            parts: null,
            content: walked.content,
            assets: walked.assets,
            notes: ['Results details DOM export via Playwright MCP multi-worker pool.'],
          },
        };
      }
    }
    const partIds = [...doc.querySelectorAll('form[action*="/practice/"] input[name="part"]')]
      .map(el => el.value)
      .filter(Boolean);
    if (!partIds.length) {
      throw new Error(`No part IDs found on landing page ${item.url}`);
    }
    const params = partIds.map(p => `part=${encodeURIComponent(p)}`).join('&');
    const practiceUrl = `${location.origin}/tests/${item.id}/practice/?${params}`;
    const solAnchor = [...doc.querySelectorAll('a[href]')].find(a =>
      new URL(a.getAttribute('href'), item.url).pathname.endsWith('/solutions/')
    );
    const solutionsUrl = solAnchor
      ? new URL(solAnchor.getAttribute('href'), item.url).href
      : `${item.url.replace(/\/+$/, '')}/solutions/`;
    const [pracRes, solRes] = await Promise.all([fetchDoc(practiceUrl), fetchDoc(solutionsUrl)]);
    if (pracRes.blocked || solRes.blocked) {
      return {
        testId: item.id,
        status: 'blocked',
        blocked: pracRes.blocked || solRes.blocked,
        url: pracRes.blocked ? pracRes.url : solRes.url,
      };
    }
    const data = mergePracticeAndSolutions(pracRes.doc, solRes.doc, {
      ...item,
      practiceUrl,
      solutionsUrl,
    });
    return { testId: item.id, status: 'ok', mode: 'practice+solutions', data };
  }

  const pending = [...items];
  const pool = {
    total: items.length,
    active: 0,
    done: 0,
    aborted: false,
    queue: [],
  };
  window.__engflexIeltsPool = pool;

  async function worker() {
    while (pending.length && !pool.aborted) {
      const item = pending.shift();
      if (!item) break;
      pool.active++;
      try {
        const res = await processOne(item);
        if (res.status === 'blocked') pool.aborted = true;
        pool.queue.push(res);
      } catch (err) {
        pool.queue.push({ testId: item.id, status: 'error', error: String(err && err.stack ? err.stack : err) });
      } finally {
        pool.active--;
        pool.done++;
      }
    }
  }

  const count = Math.max(1, Math.min(concurrency || 5, items.length || 1));
  for (let i = 0; i < count; i++) {
    void worker();
  }
  return { started: true, total: pool.total, workers: count };
}"""

POLL_CRAWL_POOL_JS = r"""() => {
  const pool = window.__engflexIeltsPool;
  if (!pool) return { missing: true };
  const item = pool.queue.shift() || null;
  return {
    total: pool.total,
    active: pool.active,
    done: pool.done,
    remainingQueue: pool.queue.length,
    aborted: pool.aborted,
    finished: pool.active === 0 && pool.done >= pool.total && pool.queue.length === 0,
    item,
  };
}"""


def slugify_test_slug(raw_slug, test_id):
    slug = re.sub(r"[^a-z0-9]+", "-", (raw_slug or "").lower()).strip("-")
    return slug or f"study4-ielts-{test_id}"


def classify_discovered_test(entry):
    """Return (skill, sub_type, category_slug) or None if not IELTS Listening/Reading."""
    tags = [t.strip().lower() for t in entry.get("tags", [])]
    skill = None
    for candidate in ("listening", "reading", "writing", "speaking"):
        if candidate in tags:
            skill = candidate
            break
    if skill is None:
        m = re.search(r"-(listening|reading|writing|speaking)-", entry.get("slug", "").lower())
        if m:
            skill = m[1]
    if skill not in {"listening", "reading"}:
        return None
    if any("general" in t for t in tags) or entry.get("slug", "").lower().startswith("gt-"):
        return skill, "general_training", "ielts-general"
    if any("academic" in t for t in tags) or "ielts" in entry.get("slug", "").lower():
        return skill, "academic", "ielts-academic"
    return None


def find_valid_existing_export(crawl_root, test_id):
    """Return newest export.json path under crawl_root/study4/tests/<id>/runs that validates."""
    runs_dir = Path(crawl_root) / "study4" / "tests" / str(test_id) / "runs"
    if not runs_dir.is_dir():
        return None
    for run_dir in sorted(runs_dir.iterdir(), reverse=True):
        export_path = run_dir / "export.json"
        if not export_path.is_file():
            continue
        try:
            data = json.loads(export_path.read_text(encoding="utf-8"))
            validate_ielts_export(data)
            return export_path
        except Exception:
            continue
    return None


def decode_mcp_json(result, tool_name):
    check_tool_result(result, tool_name)
    for block in result.content:
        if getattr(block, "type", None) != "text":
            continue
        raw = block.text.strip()
        candidates = [raw]
        if "### Result\n" in raw:
            candidates.insert(0, raw.split("### Result\n", 1)[1].split("\n### ", 1)[0].strip())
        for candidate in candidates:
            if candidate.startswith("```"):
                candidate = "\n".join(candidate.splitlines()[1:-1])
            try:
                return json.loads(candidate)
            except json.JSONDecodeError:
                continue
    raise RuntimeError(f"Could not parse JSON from {tool_name} response")


async def ensure_study4_tab(session):
    result = await session.call_tool("browser_tabs", {"action": "list"})
    check_tool_result(result, "browser_tabs")
    text = "\n".join(
        block.text for block in result.content if getattr(block, "type", None) == "text"
    )
    study4_tabs = []
    for line in text.splitlines():
        m = re.match(r"^\s*-\s*(\d+):.*?\((https?://[^)]+)\)", line)
        if m:
            idx = int(m[1])
            parsed = urlsplit(m[2])
            if parsed.hostname in {"study4.com", "www.study4.com"}:
                study4_tabs.append((idx, m[2]))
    if study4_tabs:
        await session.call_tool("browser_tabs", {"action": "select", "index": study4_tabs[0][0]})
        return study4_tabs[0][0]
    await session.call_tool(
        "browser_tabs", {"action": "new", "url": "https://study4.com/tests/ielts/"}
    )
    for _ in range(20):
        try:
            host = decode_mcp_json(
                await session.call_tool("browser_evaluate", {"function": "() => location.hostname"}),
                "browser_evaluate",
            )
            if host in {"study4.com", "www.study4.com"}:
                return None
        except Exception:
            pass
        await asyncio.sleep(0.5)
    raise RuntimeError("Timed out waiting for Study4 tab to load")


async def discover_all_tests(session, workers):
    first = decode_mcp_json(
        await session.call_tool(
            "browser_evaluate", {"function": f"() => ({DISCOVER_PAGE_JS})(1)"}
        ),
        "browser_evaluate",
    )
    if first.get("blocked"):
        raise RuntimeError(f"Blocked during discovery ({first['blocked']}): {first.get('url')}")
    if first.get("error"):
        raise RuntimeError(first["error"])
    max_page = first.get("maxPage", 1)
    by_id = {item["id"]: item for item in first.get("tests", [])}

    pages = list(range(2, max_page + 1))
    for i in range(0, len(pages), workers):
        chunk = pages[i : i + workers]
        js = (
            f"async () => Promise.all({json.dumps(chunk)}.map(p => ({DISCOVER_PAGE_JS})(p)))"
        )
        batch_res = decode_mcp_json(
            await session.call_tool("browser_evaluate", {"function": js}),
            "browser_evaluate",
        )
        for page_res in batch_res:
            if page_res.get("blocked"):
                raise RuntimeError(
                    f"Blocked during discovery ({page_res['blocked']}): {page_res.get('url')}"
                )
            if page_res.get("error"):
                raise RuntimeError(page_res["error"])
            for item in page_res.get("tests", []):
                by_id.setdefault(item["id"], item)
    return list(by_id.values())


async def download_asset_async(asset, test_root, client, semaphore, suggested_name=None):
    url = asset["url"]
    parsed = urlsplit(url)
    if parsed.scheme not in {"http", "https"} or not parsed.netloc or parsed.username or parsed.password:
        raise ValueError("Asset requires a valid HTTP(S) URL")
    staging = test_root / "media" / ".staging"
    staging.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=staging, suffix=".part", delete=False) as handle:
        temporary = Path(handle.name)
    try:
        async with semaphore:
            digest = hashlib.sha256()
            size = 0
            async with client.stream("GET", url) as response:
                response.raise_for_status()
                if urlsplit(str(response.url)).scheme not in {"http", "https"}:
                    raise ValueError("Invalid asset redirect")
                with temporary.open("wb") as output:
                    async for chunk in response.aiter_bytes(65536):
                        output.write(chunk)
                        digest.update(chunk)
                        size += len(chunk)
        if not size:
            raise ValueError("Downloaded asset is empty")
        content_type, extension = media_format(temporary, asset["kind"])
        checksum = digest.hexdigest()
        filename = (
            suggested_name
            if suggested_name and suggested_name.endswith(extension)
            else (f"{suggested_name}{extension}" if suggested_name else f"{checksum}{extension}")
        )
        directory = "images" if asset["kind"] == "image" else "audio"
        relative = Path("media") / directory / f"{checksum}{extension}"
        destination = test_root / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        if destination.exists():
            with destination.open("rb") as existing:
                if hashlib.file_digest(existing, "sha256").hexdigest() != checksum:
                    raise ValueError("Existing local asset failed SHA-256 verification")
        else:
            import shutil

            shutil.copyfile(temporary, destination)
        return {
            **asset,
            "status": "downloaded",
            "sourceId": relative.as_posix(),
            "localPath": relative.as_posix(),
            "filename": filename,
            "sha256": checksum,
            "bytes": size,
            "contentType": content_type,
        }
    finally:
        temporary.unlink(missing_ok=True)


async def save_ielts_export_bundle(data, crawl_root, http_client, media_sem):
    source = urlsplit(data.get("source", {}).get("url", ""))
    match = re.match(r"^/tests/(\d+)(?:/|$)", source.path)
    if source.hostname not in {"study4.com", "www.study4.com"} or not match:
        raise ValueError("Cannot organize export without a Study4 exam source URL")
    test_id = match[1]
    test_root = Path(crawl_root).resolve() / "study4" / "tests" / test_id
    run_id = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S.%fZ")
    run_root = test_root / "runs" / run_id
    run_root.mkdir(parents=True, exist_ok=False)
    save_json(run_root / "raw.json", data)

    asset_name_map = compute_asset_names(data.get("content", []), data.get("assets", []))
    assets = data.get("assets", [])

    async def safe_dl(asset):
        try:
            return await download_asset_async(
                asset,
                test_root,
                http_client,
                media_sem,
                suggested_name=asset_name_map.get(asset["id"]),
            )
        except Exception as err:
            return {**asset, "status": "failed", "error": redact_secrets(str(err))}

    manifest_assets = await asyncio.gather(*(safe_dl(a) for a in assets)) if assets else []
    failures = sum(entry["status"] == "failed" for entry in manifest_assets)
    manifest = {
        "schemaVersion": "1.0.0",
        "source": data["source"],
        "sourceTestId": test_id,
        "runId": run_id,
        "assetRoot": "../..",
        "status": "incomplete" if failures else "complete",
        "objectKeyPattern": "ielts/<category-slug>/<test-slug>/{audio,images}/<filename>",
        "minioBucket": None,
        "assets": manifest_assets,
        "downloadedCount": len(manifest_assets) - failures,
        "failedCount": failures,
    }
    save_json(run_root / "media-manifest.json", manifest)
    packaged = {
        **data,
        "assets": manifest_assets,
        "media_manifest": "media-manifest.json",
        "asset_root": "../..",
        "media_download_complete": not failures,
    }
    export_path = run_root / "export.json"
    save_json(export_path, packaged)
    if failures:
        raise RuntimeError(f"Media bundle incomplete: {failures} failed in {run_root}")
    validate_ielts_export(packaged)
    return export_path


def publish_and_collect_import_spec(export_path, category_slug, test_slug, sub_type, *, do_publish):
    import publish_ielts
    from toeic_storage import minio_client

    content, media = publish_ielts.prepare(
        export_path, category_slug=category_slug, test_slug=test_slug, sub_type=sub_type
    )
    output_root = ROOT / "scripts" / "ielts_pipeline" / "output"
    target = publish_ielts.export_package(content, media, output_root, category_slug, test_slug)
    receipt = {
        "status": "validated-local",
        "sourceExport": str(Path(export_path).resolve()),
        "package": str(target.parent),
        "skill": content["skill"],
        "sections": len(content["sections"]),
        "questions": sum(len(g["questions"]) for s in content["sections"] for g in s["questionGroups"]),
        "media": len(media),
        "dbWritten": False,
        "sourceReview": "not-attested",
    }
    if do_publish:
        load_dotenv(ROOT / "apps/api/.env")
        key = publish_ielts.publish(minio_client(), content, media, category_slug, test_slug)
        receipt["object"] = f"{publish_ielts.SEED_BUCKET}/{key}"
        receipt["status"] = "published-verified"
    target.parent.with_suffix(".receipt.json").write_bytes(publish_ielts.encode(receipt))
    return receipt


def import_batch_to_postgres(specs, *, apply_db):
    import import_ielts
    import psycopg
    from psycopg.types.json import Jsonb
    from toeic_storage import minio_client

    load_dotenv(ROOT / "apps/api/.env")
    client = minio_client()
    results = []
    valid_packages = []
    for spec in specs:
        try:
            pkg = import_ielts.read_package(client, spec["source_id"], spec["content_key"])
            valid_packages.append((spec, pkg))
        except Exception as err:
            results.append({**spec, "db_status": "import-validation-failed", "error": str(err)})

    if not valid_packages:
        return results

    with psycopg.connect(os.environ["DATABASE_URL"]) as connection:
        with connection.transaction():
            for spec, package in valid_packages:
                content = package["content"]
                category = connection.execute(
                    "SELECT id, type, sub_type FROM exam_categories WHERE slug = %s FOR SHARE",
                    (package["category"],),
                ).fetchone()
                if not category or category[1:] != ("ielts", content["subType"]):
                    raise ValueError(f"Missing or mismatched IELTS category: {package['category']}")
                existing = connection.execute(
                    "SELECT id, slug, source_key, content, category_id, skill, sub_type "
                    "FROM exam_tests WHERE slug = %s OR source_key = %s",
                    (package["slug"], package["sourceKey"]),
                ).fetchall()
                if existing:
                    if len(existing) != 1 or existing[0][1:] != (
                        package["slug"],
                        package["sourceKey"],
                        content,
                        category[0],
                        content["skill"],
                        content["subType"],
                    ):
                        results.append(
                            {
                                **spec,
                                "db_status": "conflict-skipped",
                                "error": "Existing exam differs; refusing to overwrite",
                            }
                        )
                    else:
                        results.append(
                            {"id": str(existing[0][0]), **spec, "db_status": "already-imported"}
                        )
                elif apply_db:
                    row = connection.execute(
                        "INSERT INTO exam_tests (category_id, source_key, slug, title, content, skill, sub_type, status, origin) "
                        "VALUES (%s,%s,%s,%s,%s,%s,%s,'published','import') RETURNING id",
                        (
                            category[0],
                            package["sourceKey"],
                            package["slug"],
                            content["title"],
                            Jsonb(content),
                            content["skill"],
                            content["subType"],
                        ),
                    ).fetchone()
                    results.append({"id": str(row[0]), **spec, "db_status": "imported"})
                else:
                    results.append({**spec, "db_status": "validated-dry-run"})
    return results


async def open_mcp_session(stack, args):
    from mcp import ClientSession, StdioServerParameters
    from mcp.client.stdio import stdio_client
    from mcp.client.streamable_http import streamablehttp_client

    if args.mcp_url:
        transport = streamablehttp_client(args.mcp_url)
    else:
        command = args.command or ("npx.cmd" if os.name == "nt" else "npx")
        server_args = args.server_arg or ["-y", "@playwright/mcp@latest", "--extension"]
        if args.browser_executable:
            executable = Path(args.browser_executable).resolve()
            if not executable.is_file():
                raise FileNotFoundError(f"Browser executable not found: {executable}")
            server_args = [*server_args, "--executable-path", str(executable)]
        token = os.environ.get("PLAYWRIGHT_MCP_EXTENSION_TOKEN")
        if not token:
            load_dotenv(ROOT / ".env")
            token = os.environ.get("PLAYWRIGHT_MCP_EXTENSION_TOKEN")
        server_env = {"PLAYWRIGHT_MCP_EXTENSION_TOKEN": token} if token else None
        transport = stdio_client(StdioServerParameters(command=command, args=server_args, env=server_env))
    streams = await stack.enter_async_context(transport)
    session = await stack.enter_async_context(ClientSession(streams[0], streams[1]))
    await session.initialize()
    return session


def discover_local_existing_exports(crawl_root):
    tests_dir = Path(crawl_root).resolve() / "study4" / "tests"
    if not tests_dir.is_dir():
        return []
    found = []
    for test_dir in sorted(tests_dir.iterdir()):
        if not test_dir.is_dir() or not test_dir.name.isdigit():
            continue
        export_path = find_valid_existing_export(crawl_root, test_dir.name)
        if export_path is None:
            continue
        data = json.loads(export_path.read_text(encoding="utf-8"))
        skill = source_skill(data)
        sub_type = source_sub_type(data)
        if skill not in {"listening", "reading"} or sub_type not in {"academic", "general_training"}:
            continue
        raw_slug = urlsplit(data.get("source", {}).get("url", "")).path.strip("/").split("/")
        slug_part = raw_slug[2] if len(raw_slug) >= 3 else f"study4-ielts-{test_dir.name}"
        found.append(
            {
                "id": test_dir.name,
                "slug": slug_part,
                "url": data["source"]["url"],
                "title": data["source"].get("title", slug_part),
                "tags": data["source"].get("tags", []),
                "skill": skill,
                "sub_type": sub_type,
                "category_slug": "ielts-general" if sub_type == "general_training" else "ielts-academic",
                "test_slug": slugify_test_slug(slug_part, test_dir.name),
                "export_path": export_path,
                "crawl_status": "skipped_existing",
            }
        )
    return found


async def run_batch(args):
    import httpx

    crawl_root = Path(args.crawl_root).resolve()
    load_dotenv(ROOT / ".env")
    load_dotenv(ROOT / "apps/api/.env")

    discovered = []
    crawled_exports = []
    skipped_non_lr = []
    crawl_failures = []
    blocked_event = None
    existing_exports = []

    if args.sync_existing_only:
        existing_exports = discover_local_existing_exports(crawl_root)
        discovered = list(existing_exports)
        print(f"Found {len(existing_exports)} valid local IELTS exports to sync.")
    else:
        async with AsyncExitStack() as stack:
            session = await open_mcp_session(stack, args)
            await ensure_study4_tab(session)

            if args.urls_file:
                raw_urls = [
                    line.strip()
                    for line in Path(args.urls_file).read_text(encoding="utf-8").splitlines()
                    if line.strip() and not line.strip().startswith("#")
                ]
                for u in raw_urls:
                    m = re.match(r"^https://(?:www\.)?study4\.com/tests/(\d+)/([^/]+)/", u)
                    if m:
                        discovered.append(
                            {"id": m[1], "slug": m[2], "url": f"https://study4.com/tests/{m[1]}/{m[2]}/", "title": m[2], "tags": []}
                        )
            else:
                discovered = await discover_all_tests(session, args.workers)

            targets = []
            for entry in discovered:
                classified = classify_discovered_test(entry)
                if classified is None:
                    skipped_non_lr.append(entry)
                    continue
                skill, sub_type, category_slug = classified
                test_slug = slugify_test_slug(entry["slug"], entry["id"])
                item = {
                    **entry,
                    "skill": skill,
                    "sub_type": sub_type,
                    "category_slug": category_slug,
                    "test_slug": test_slug,
                }
                existing = None if args.recrawl else find_valid_existing_export(crawl_root, entry["id"])
                if existing is not None:
                    existing_exports.append({**item, "export_path": existing, "crawl_status": "skipped_existing"})
                else:
                    targets.append(item)

            if args.limit and len(targets) > args.limit:
                targets = targets[: args.limit]

            print(
                f"Discovered {len(discovered)} tests: {len(existing_exports)} existing valid, "
                f"{len(targets)} to crawl with {args.workers} workers, {len(skipped_non_lr)} skipped (non-L/R)."
            )

            if targets:
                start_js = f"() => ({START_CRAWL_POOL_JS})({json.dumps(targets)}, {int(args.workers)})"
                start_res = decode_mcp_json(
                    await session.call_tool("browser_evaluate", {"function": start_js}),
                    "browser_evaluate",
                )
                print(f"Started Playwright MCP crawl pool: {start_res}")

                item_by_id = {item["id"]: item for item in targets}
                media_sem = asyncio.Semaphore(max(2, args.workers * 2))
                pending_tasks = []

                async with httpx.AsyncClient(
                    follow_redirects=True,
                    timeout=60,
                    headers={"User-Agent": "Engflex-Study4-Exporter/1.0", "Referer": "https://study4.com/"},
                ) as http_client:

                    async def finalize_crawled(item, payload):
                        try:
                            payload["exported_at"] = datetime.now(timezone.utc).isoformat()
                            exp_path = await save_ielts_export_bundle(payload, crawl_root, http_client, media_sem)
                            crawled_exports.append({**item, "export_path": exp_path, "crawl_status": "crawled"})
                        except Exception as err:
                            crawl_failures.append({**item, "stage": "media_or_validate", "error": str(err)})

                    while True:
                        poll = decode_mcp_json(
                            await session.call_tool(
                                "browser_evaluate", {"function": f"() => ({POLL_CRAWL_POOL_JS})()"}
                            ),
                            "browser_evaluate",
                        )
                        if poll.get("missing"):
                            raise RuntimeError("Crawl pool disappeared from browser tab")
                        res = poll.get("item")
                        if res:
                            item = item_by_id[res["testId"]]
                            if res["status"] == "ok":
                                pending_tasks.append(asyncio.create_task(finalize_crawled(item, res["data"])))
                            elif res["status"] == "blocked":
                                blocked_event = res
                                print(f"Stopped by {res.get('blocked')} at {res.get('url')}", file=sys.stderr)
                            else:
                                crawl_failures.append({**item, "stage": "browser_crawl", "error": res.get("error")})
                        elif poll.get("finished"):
                            break
                        else:
                            await asyncio.sleep(0.25)

                    if pending_tasks:
                        await asyncio.gather(*pending_tasks)

    all_ready = existing_exports + crawled_exports
    publish_results = []
    publish_failures = []
    import_specs = []
    pub_sem = asyncio.Semaphore(max(1, args.workers))

    async def run_publish(item):
        async with pub_sem:
            try:
                receipt = await asyncio.to_thread(
                    publish_and_collect_import_spec,
                    item["export_path"],
                    item["category_slug"],
                    item["test_slug"],
                    item["sub_type"],
                    do_publish=not args.no_publish,
                )
                publish_results.append({**item, "export_path": str(item["export_path"]), "receipt": receipt})
                if not args.no_publish:
                    import_specs.append(
                        {
                            "source_id": item["id"],
                            "content_key": f"published/ielts/{item['category_slug']}/{item['test_slug']}/content.json",
                            "test_slug": item["test_slug"],
                        }
                    )
            except Exception as err:
                publish_failures.append(
                    {
                        "id": item["id"],
                        "slug": item["test_slug"],
                        "export_path": str(item["export_path"]),
                        "stage": "prepare_or_publish",
                        "error": str(err),
                    }
                )

    if all_ready:
        await asyncio.gather(*(run_publish(item) for item in all_ready))

    db_results = []
    if import_specs and not args.no_import_db:
        db_results = import_batch_to_postgres(import_specs, apply_db=not args.dry_run)

    ts = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S.%fZ")
    report = {
        "schema_version": 1,
        "created_at": datetime.now(timezone.utc).isoformat(),
        "workers": args.workers,
        "discovered_total": len(discovered),
        "skipped_non_lr_count": len(skipped_non_lr),
        "existing_reused_count": len(existing_exports),
        "crawled_success_count": len(crawled_exports),
        "crawl_failure_count": len(crawl_failures),
        "published_count": len(publish_results),
        "publish_failure_count": len(publish_failures),
        "db_results": db_results,
        "blocked": blocked_event,
        "crawl_failures": crawl_failures,
        "publish_failures": publish_failures,
        "skipped_non_lr": [
            {"id": x["id"], "url": x["url"], "tags": x.get("tags", [])} for x in skipped_non_lr
        ],
    }
    report_path = crawl_root / "study4" / f"ielts-full-crawl-report-{ts}.json"
    report_path.parent.mkdir(parents=True, exist_ok=True)
    save_json(report_path, report)
    print(f"Batch report saved: {report_path}")
    print(
        json.dumps(
            {
                "discovered": report["discovered_total"],
                "existing_reused": report["existing_reused_count"],
                "crawled_ok": report["crawled_success_count"],
                "crawl_failed": report["crawl_failure_count"],
                "published": report["published_count"],
                "publish_failed": report["publish_failure_count"],
                "db_count": len(db_results),
                "blocked": blocked_event,
            },
            ensure_ascii=False,
        )
    )
    if blocked_event:
        raise RuntimeError(f"Crawl halted due to {blocked_event.get('blocked')} block")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    transport = parser.add_mutually_exclusive_group()
    transport.add_argument("--mcp-url", help="Streamable HTTP Playwright MCP endpoint")
    transport.add_argument("--command", help="stdio MCP executable (default: npx.cmd on Windows)")
    parser.add_argument("--server-arg", action="append", help="Repeat for stdio server args")
    parser.add_argument("--browser-executable", help="Browser executable for Playwright MCP stdio")
    parser.add_argument("--workers", type=int, default=5, help="Parallel crawl/publish workers (default: 5)")
    parser.add_argument("--crawl-root", default=str(ROOT / "docs/crawl"), help="Crawl archive root")
    parser.add_argument("--urls-file", type=Path, help="Optional file of Study4 test URLs instead of discovery")
    parser.add_argument("--limit", type=int, help="Max new tests to crawl in this run")
    parser.add_argument("--recrawl", action="store_true", help="Re-crawl even if a valid local export exists")
    parser.add_argument("--sync-existing-only", action="store_true", help="Only publish/import existing valid local exports")
    parser.add_argument("--no-publish", action="store_true", help="Validate/export locally without MinIO upload")
    parser.add_argument("--no-import-db", action="store_true", help="Skip PostgreSQL exam_tests import")
    parser.add_argument("--dry-run", action="store_true", help="Run PostgreSQL import in dry-run mode")
    parser.add_argument("--debug", action="store_true")
    args = parser.parse_args()
    if args.workers < 1:
        parser.error("--workers must be >= 1")
    if not args.mcp_url and not args.browser_executable:
        load_dotenv(ROOT / ".env")
        args.browser_executable = os.environ.get("PLAYWRIGHT_MCP_EXECUTABLE_PATH")
    try:
        asyncio.run(run_batch(args))
    except KeyboardInterrupt:
        return 130
    except Exception as err:
        print(f"Batch failed: {redact_secrets(str(err))}", file=sys.stderr)
        if args.debug:
            print(redact_secrets("".join(traceback.format_exception(err))), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
