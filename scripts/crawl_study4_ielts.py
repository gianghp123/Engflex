# /// script
# requires-python = ">=3.11"
# dependencies = ["mcp>=1.20,<2", "python-dotenv>=1,<2", "httpx>=0.28,<1", "pillow>=11,<13", "mutagen>=1.47,<2", "minio>=7.2,<8"]
# ///
"""Multi-worker Playwright MCP crawler for Study4 IELTS Listening & Reading tests."""

import argparse
import asyncio
import json
import os
import re
import sys
from contextlib import AsyncExitStack
from datetime import datetime, timezone
from pathlib import Path
from types import SimpleNamespace
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
sys.path.insert(0, str(ROOT / "apps/api/scripts"))

from study4_ielts_source import source_skill, validate_ielts_export
from study4_mcp_export import (
    EXPORT_JS,
    check_tool_result,
    decode_export,
    describe_error,
    save_bundle,
)

DEFAULT_CRAWL_ROOT = ROOT / "docs/crawl"
DEFAULT_AUTH_STATE = DEFAULT_CRAWL_ROOT / "study4/.auth-state.json"
DEFAULT_AUTH_PROFILE = DEFAULT_CRAWL_ROOT / "study4/.mcp-auth-profile"
DEFAULT_CATALOG_PATH = DEFAULT_CRAWL_ROOT / "study4/ielts-catalog.json"

LIST_JS = r"""() => {
  const cards = [...document.querySelectorAll('.testitem-wrapper')];
  const tests = cards.map(card => {
    const a = card.querySelector('a[href^="/tests/"]');
    const titleEl = card.querySelector('.testitem-title, h2, h3');
    const tags = [...card.querySelectorAll('.testitem-tag, .badge, .tag')]
      .map(el => el.textContent.trim()).filter(Boolean);
    return a ? {
      href: a.getAttribute('href'),
      title: (titleEl ? titleEl.textContent : a.textContent).trim(),
      tags,
    } : null;
  }).filter(Boolean);
  const pageLinks = [...document.querySelectorAll('.pagination a')]
    .map(a => a.getAttribute('href')).filter(Boolean);
  return { url: location.href, tests, pageLinks };
}"""

LOGIN_CHECK_JS = r"""() => ({
  href: location.href,
  pathname: location.pathname,
  hasMyAccount: !!document.querySelector('a[href*="/my-account/"]'),
  hasLoginLink: !!document.querySelector('a[href*="/login"]'),
})"""

LANDING_INSPECT_JS = r"""() => {
  const links = [...document.querySelectorAll('a[href]')].map(a => {
    try {
      const u = new URL(a.href, location.href);
      return u.origin === location.origin ? u.pathname : null;
    } catch { return null; }
  }).filter(Boolean);
  const detailsLink = links.find(p => /^\/tests\/\d+\/[^/]+\/results\/\d+\/details\/$/.test(p)) || null;
  const resultLink = links.find(p => /^\/tests\/\d+\/[^/]+\/results\/\d+\/$/.test(p)) || null;
  const solutionsLink = links.find(p => /^\/tests\/\d+\/[^/]+\/solutions\/$/.test(p)) || null;
  const startForm = document.querySelector('form[action*="/start/"]');
  const startAction = startForm ? new URL(startForm.getAttribute('action'), location.href).href : null;
  const bodyText = document.body ? document.body.innerText : '';
  const hasLoginLink = !!document.querySelector('a[href*="/login"]');
  const hasMyAccount = !!document.querySelector('a[href*="/my-account/"]');
  const vipLocked = !startAction && !detailsLink && !resultLink && !solutionsLink &&
    /nâng cấp|vip|mua khóa|unlock|pro/i.test(bodyText);
  return {
    url: location.href,
    hasMyAccount,
    hasLoginLink,
    detailsLink: detailsLink ? location.origin + detailsLink : null,
    resultDetailsLink: resultLink ? location.origin + resultLink + 'details/' : null,
    solutionsLink: solutionsLink ? location.origin + solutionsLink : null,
    startAction,
    vipLocked,
  };
}"""

SUBMIT_START_JS = r"""() => {
  const submitBtn = document.querySelector('#submit-test, button.btn-submit, button[type="submit"]') ||
    [...document.querySelectorAll('button, a.btn')].find(el => /nộp bài|submit/i.test(el.textContent));
  if (!submitBtn) return { clicked: false, reason: 'missing_submit_button', url: location.href };
  window.confirm = () => true;
  submitBtn.click();
  return { clicked: true, text: submitBtn.textContent.trim(), url: location.href };
}"""


def parse_eval_json(result, tool_name="browser_evaluate"):
    check_tool_result(result, tool_name)
    for block in result.content:
        if getattr(block, "type", None) != "text":
            continue
        raw = block.text.strip()
        if "### Result\n" in raw:
            raw = raw.split("### Result\n", 1)[1].split("\n### ", 1)[0].strip()
        if raw.startswith("```"):
            raw = "\n".join(raw.splitlines()[1:-1])
        try:
            return json.loads(raw)
        except json.JSONDecodeError:
            continue
    raise RuntimeError(f"Unable to decode JSON from {tool_name} output")


def mcp_server_params(server_args):
    from mcp import StdioServerParameters

    cmd = "npx.cmd" if os.name == "nt" else "npx"
    return StdioServerParameters(command=cmd, args=server_args)


async def open_mcp_session(stack, server_args):
    from mcp import ClientSession
    from mcp.client.stdio import stdio_client

    streams = await stack.enter_async_context(stdio_client(mcp_server_params(server_args)))
    session = await stack.enter_async_context(ClientSession(streams[0], streams[1]))
    await session.initialize()
    return session


async def login_and_save_auth(auth_state_path: Path, profile_dir: Path, timeout_s: float = 300.0):
    """Open one headed Playwright MCP window so the user can sign in once, then save storageState."""
    auth_state_path = auth_state_path.resolve()
    profile_dir = profile_dir.resolve()
    auth_state_path.parent.mkdir(parents=True, exist_ok=True)
    profile_dir.mkdir(parents=True, exist_ok=True)
    server_args = [
        "-y",
        "@playwright/mcp@latest",
        "--user-data-dir",
        str(profile_dir),
        "--snapshot-mode",
        "none",
    ]
    async with AsyncExitStack() as stack:
        session = await open_mcp_session(stack, server_args)
        await session.call_tool("browser_navigate", {"url": "https://study4.com/tests/ielts/"})
        state = parse_eval_json(await session.call_tool("browser_evaluate", {"function": LOGIN_CHECK_JS}))
        if not state.get("hasMyAccount"):
            print("Opening https://study4.com/login/ — please log in to Study4 in the browser window...", flush=True)
            await session.call_tool("browser_navigate", {"url": "https://study4.com/login/"})
            deadline = asyncio.get_running_loop().time() + timeout_s
            while True:
                if asyncio.get_running_loop().time() > deadline:
                    raise TimeoutError("Timed out waiting for Study4 login in Playwright browser.")
                await asyncio.sleep(2.0)
                try:
                    state = parse_eval_json(await session.call_tool("browser_evaluate", {"function": LOGIN_CHECK_JS}))
                except Exception:
                    continue
                if state.get("hasMyAccount") and "/login" not in (state.get("pathname") or ""):
                    break
        print("Study4 login detected! Saving storageState...", flush=True)
        res = await session.call_tool(
            "browser_run_code_unsafe",
            {"code": f"async (page) => {{ await page.context().storageState({{ path: {str(auth_state_path)!r} }}); return {{ saved: true }}; }}"},
        )
        check_tool_result(res, "browser_run_code_unsafe")
        payload = json.loads(auth_state_path.read_text(encoding="utf-8"))
        cookies = [c for c in payload.get("cookies", []) if "study4.com" in c.get("domain", "")]
        print(f"Saved auth state to {auth_state_path} ({len(cookies)} study4 cookies).", flush=True)


async def discover_catalog(catalog_path: Path, include_general: bool = False):
    server_args = ["-y", "@playwright/mcp@latest", "--isolated", "--headless", "--snapshot-mode", "none"]
    async with AsyncExitStack() as stack:
        session = await open_mcp_session(stack, server_args)

        async def crawl_cat(base_url):
            seen, queue, items = set(), [base_url], {}
            while queue:
                url = queue.pop(0)
                if url in seen:
                    continue
                seen.add(url)
                await session.call_tool("browser_navigate", {"url": url})
                data = parse_eval_json(await session.call_tool("browser_evaluate", {"function": LIST_JS}))
                for item in data["tests"]:
                    m = re.match(r"^/tests/(\d+)/([^/]+)/", item["href"])
                    if m:
                        items[m[1]] = {"id": m[1], "slug": m[2], "url": "https://study4.com" + item["href"], **item}
                for href in data["pageLinks"]:
                    next_url = base_url.split("?")[0] + href if href.startswith("?") else ("https://study4.com" + href if href.startswith("/") else href)
                    if next_url not in seen and next_url not in queue:
                        queue.append(next_url)
            return sorted(items.values(), key=lambda x: int(x["id"]))

        out = {"academic": await crawl_cat("https://study4.com/tests/ielts/")}
        if include_general:
            out["general"] = await crawl_cat("https://study4.com/tests/ielts-general/")
        catalog_path.parent.mkdir(parents=True, exist_ok=True)
        catalog_path.write_text(json.dumps(out, ensure_ascii=False, indent=2), encoding="utf-8")
        return out


def has_valid_local_export(test_id: str, crawl_root: Path) -> Path | None:
    runs_dir = crawl_root / "study4" / "tests" / test_id / "runs"
    if not runs_dir.is_dir():
        return None
    for run_dir in sorted(runs_dir.iterdir(), reverse=True):
        export_path = run_dir / "export.json"
        if not export_path.is_file():
            continue
        try:
            data = json.loads(export_path.read_text(encoding="utf-8"))
            validate_exam_export(data)
            return export_path
        except Exception:
            continue
    return None


async def wait_for_selector(session, selector: str, timeout_s: float = 25.0):
    deadline = asyncio.get_running_loop().time() + timeout_s
    while True:
        found = parse_eval_json(
            await session.call_tool(
                "browser_evaluate",
                {"function": f"() => !!document.querySelector({selector!r})"},
            )
        )
        if found:
            return True
        if asyncio.get_running_loop().time() > deadline:
            return False
        await asyncio.sleep(0.5)


async def export_one_test(session, item: dict, crawl_root: Path):
    test_url = item["url"]
    await session.call_tool("browser_navigate", {"url": test_url})
    info = parse_eval_json(await session.call_tool("browser_evaluate", {"function": LANDING_INSPECT_JS}))
    if not info.get("hasMyAccount") and info.get("hasLoginLink"):
        raise RuntimeError("Study4 session is not logged in (auth state expired or missing)")
    if info.get("vipLocked"):
        return {"id": item["id"], "slug": item["slug"], "url": test_url, "status": "skipped_vip"}

    review_url = info.get("detailsLink") or info.get("resultDetailsLink") or info.get("solutionsLink")
    if not review_url:
        start_action = info.get("startAction")
        if not start_action:
            return {"id": item["id"], "slug": item["slug"], "url": test_url, "status": "skipped_no_start"}
        await session.call_tool("browser_navigate", {"url": start_action})
        ready = await wait_for_selector(session, ".test-content, .practice-test-wrapper", timeout_s=20.0)
        if not ready:
            return {"id": item["id"], "slug": item["slug"], "url": test_url, "status": "failed", "error": "Start page did not load test content"}
        clicked = parse_eval_json(await session.call_tool("browser_evaluate", {"function": SUBMIT_START_JS}))
        if not clicked.get("clicked"):
            return {"id": item["id"], "slug": item["slug"], "url": test_url, "status": "failed", "error": f"Submit failed: {clicked}"}
        # Wait for redirect to /results/<rid>/ (clicking modal confirm if one appears).
        deadline = asyncio.get_running_loop().time() + 25.0
        result_path = None
        while asyncio.get_running_loop().time() <= deadline:
            await asyncio.sleep(0.75)
            probe = parse_eval_json(
                await session.call_tool(
                    "browser_evaluate",
                    {"function": r"""() => {
                        const modalBtn = document.querySelector('.modal.show button.btn-primary, .swal2-confirm, button[data-confirm]');
                        if (modalBtn) modalBtn.click();
                        return { pathname: location.pathname, href: location.href };
                    }"""},
                )
            )
            if re.search(r"/results/\d+/", probe.get("pathname") or ""):
                m = re.match(r"^(/tests/\d+/[^/]+/results/\d+/)", probe["pathname"])
                if m:
                    result_path = "https://study4.com" + m[1] + "details/"
                    break
        if not result_path:
            return {"id": item["id"], "slug": item["slug"], "url": test_url, "status": "failed", "error": "Timed out waiting for /results/<id>/ after submit"}
        review_url = result_path

    await session.call_tool("browser_navigate", {"url": review_url})
    ready = await wait_for_selector(session, ".question-wrapper", timeout_s=25.0)
    if not ready:
        return {"id": item["id"], "slug": item["slug"], "url": review_url, "status": "failed", "error": "Review details page missing .question-wrapper"}

    script = EXPORT_JS.replace("__SELECTOR__", "null")
    result = await session.call_tool("browser_evaluate", {"function": script})
    data = decode_export(result)
    data["exported_at"] = datetime.now(timezone.utc).isoformat()
    args_ns = SimpleNamespace(
        crawl_root=str(crawl_root),
        minio=False,
        keep_local_media=True,
        output=None,
    )
    run_root = await asyncio.to_thread(save_bundle, data, args_ns)
    try:
        summary = validate_exam_export(data)
    except Exception as exc:
        return {
            "id": item["id"],
            "slug": item["slug"],
            "url": review_url,
            "run_root": str(run_root),
            "status": "skipped_incomplete_source",
            "error": str(exc),
        }
    return {
        "id": item["id"],
        "slug": item["slug"],
        "url": review_url,
        "run_root": str(run_root),
        "status": "success",
        "summary": summary,
    }


async def worker_loop(worker_id: int, queue: asyncio.Queue, auth_state: Path, crawl_root: Path, results: list, lock: asyncio.Lock, report_path: Path):
    server_args = [
        "-y",
        "@playwright/mcp@latest",
        "--isolated",
        "--headless",
        "--snapshot-mode",
        "none",
        "--storage-state",
        str(auth_state.resolve()),
    ]
    async with AsyncExitStack() as stack:
        session = await open_mcp_session(stack, server_args)
        print(f"[worker-{worker_id}] Playwright MCP session ready.", flush=True)
        while True:
            try:
                item = queue.get_nowait()
            except asyncio.QueueEmpty:
                break
            try:
                res = None
                for attempt in range(1, 3):
                    try:
                        res = await asyncio.wait_for(export_one_test(session, item, crawl_root), timeout=180.0)
                        break
                    except Exception as exc:
                        if attempt == 2:
                            res = {
                                "id": item["id"],
                                "slug": item["slug"],
                                "url": item["url"],
                                "status": "failed",
                                "error": describe_error(exc),
                            }
                        else:
                            await asyncio.sleep(2.0)
                print(f"[worker-{worker_id}] {item['id']} ({item['slug']}) -> {res['status']}", flush=True)
            finally:
                async with lock:
                    results.append(res)
                    report_path.write_text(json.dumps({"results": results}, ensure_ascii=False, indent=2), encoding="utf-8")
                queue.task_done()


async def run_crawl(args):
    auth_state = Path(args.auth_state).resolve()
    if not auth_state.is_file():
        raise FileNotFoundError(f"Auth state not found: {auth_state}. Run with --login-auth first.")
    catalog_path = Path(args.catalog).resolve()
    if catalog_path.is_file() and not args.refresh_catalog:
        catalog = json.loads(catalog_path.read_text(encoding="utf-8"))
    else:
        catalog = await discover_catalog(catalog_path, include_general=False)

    crawl_root = Path(args.crawl_root).resolve()
    candidates = [
        t for t in catalog.get("academic", [])
        if any(k in t["url"].lower() for k in ("listening", "reading"))
    ]
    if args.test_ids:
        wanted = {str(x) for x in args.test_ids}
        candidates = [t for t in candidates if t["id"] in wanted]

    todo = []
    skipped_existing = []
    for item in candidates:
        if not args.force:
            existing = has_valid_local_export(item["id"], crawl_root)
            if existing is not None:
                skipped_existing.append({"id": item["id"], "slug": item["slug"], "export": str(existing)})
                continue
        todo.append(item)

    if args.limit and args.limit > 0:
        todo = todo[: args.limit]

    print(f"Candidates: {len(candidates)}, already valid local: {len(skipped_existing)}, queued: {len(todo)}, workers: {args.concurrency}", flush=True)
    if not todo:
        return 0

    queue: asyncio.Queue = asyncio.Queue()
    for item in todo:
        queue.put_nowait(item)

    ts = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    report_path = crawl_root / "study4" / f"ielts-crawl-report-{ts}.json"
    results = []
    lock = asyncio.Lock()
    num_workers = max(1, min(args.concurrency, len(todo)))
    await asyncio.gather(*(worker_loop(i + 1, queue, auth_state, crawl_root, results, lock, report_path) for i in range(num_workers)))
    print(f"Crawl finished. Report: {report_path}", flush=True)
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--login-auth", action="store_true", help="Open headed Playwright MCP browser to sign in and save storageState")
    parser.add_argument("--discover", action="store_true", help="Discover IELTS catalog from Study4")
    parser.add_argument("--refresh-catalog", action="store_true", help="Force re-fetch catalog before crawling")
    parser.add_argument("--auth-state", default=str(DEFAULT_AUTH_STATE))
    parser.add_argument("--auth-profile", default=str(DEFAULT_AUTH_PROFILE))
    parser.add_argument("--catalog", default=str(DEFAULT_CATALOG_PATH))
    parser.add_argument("--crawl-root", default=str(DEFAULT_CRAWL_ROOT))
    parser.add_argument("--concurrency", type=int, default=4)
    parser.add_argument("--limit", type=int, default=0)
    parser.add_argument("--test-ids", nargs="+")
    parser.add_argument("--force", action="store_true")
    args = parser.parse_args()

    if args.login_auth:
        asyncio.run(login_and_save_auth(Path(args.auth_state), Path(args.auth_profile)))
        return 0
    if args.discover:
        cat = asyncio.run(discover_catalog(Path(args.catalog), include_general=True))
        print(json.dumps({k: len(v) for k, v in cat.items()}))
        return 0
    return asyncio.run(run_crawl(args))


if __name__ == "__main__":
    raise SystemExit(main())
