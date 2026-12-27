"""Single-tab Playwright automation and API-first fetcher for Airtel Developer Portal.

The portal stores per-tab session state in ``sessionStorage``, requires email
OTP on login, sits behind Imperva WAF, and enforces a 30 req/min rate limit.
All requests therefore run inside the single tab where the user authenticates:

1. A targeted ``paste`` helper fixes Airtel's ``loginPass`` input bug without
   touching OTP inputs (``.otp-input``).
2. Passive listeners capture the tab's ``Authorization`` header, ``x-country``,
   and product-ID metadata as the Angular SPA loads.
3. Documentation sections are fetched directly from
   ``/portal-bff/v1/product-documentation?...&type=JSON`` via in-tab ``fetch()``
   with bounded concurrency, rate-limit pacing, and automatic retries so content
   is never truncated even on spotty connections.
"""

from __future__ import annotations

import json
import logging
import re
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import TYPE_CHECKING, Any, Optional
from urllib.parse import quote

if TYPE_CHECKING:
    from playwright.sync_api import BrowserContext, Page

from markdown import DocSection, slugify

logger = logging.getLogger("airtel_docs.portal")

DEFAULT_PORTAL_URL = "https://developers.airtelkenya.com/documentation/getting-started/1.0"

# Scoped exclusively to Airtel's login password input, which has a bug where
# handlePassword() appends only `value.slice(-1)` per input event. Replaying
# pasted text 1 char at a time keeps Angular's realPassword FormControl in sync
# without interfering with OTP inputs (.otp-input).
PASSWORD_PASTE_FIX_SCRIPT = r"""
(() => {
  const SELECTOR = 'input[matinput][formcontrolname="loginPass"]:not(.otp-input):not([maxlength="1"])';
  window.addEventListener('paste', (event) => {
    const target = event.target;
    if (!target || typeof target.matches !== 'function' || !target.matches(SELECTOR)) {
      return;
    }
    const text = (event.clipboardData || window.clipboardData)?.getData('text');
    if (!text) {
      return;
    }
    event.preventDefault();
    event.stopImmediatePropagation();

    // Reset any existing characters first so pasting replaces cleanly.
    while (target.value.length > 0) {
      target.value = target.value.slice(0, -1);
      target.dispatchEvent(new Event('input', { bubbles: true }));
    }
    for (const ch of text) {
      target.value += ch;
      target.dispatchEvent(new Event('input', { bubbles: true }));
    }
  }, true);
})();
"""

SIDEBAR_PANEL_SELECTOR = "mat-expansion-panel, .accordion-item, .sidebar-group"
SIDEBAR_HEADER_SELECTOR = "mat-expansion-panel-header, .accordion-header"
SIDEBAR_LINK_SELECTOR = (
    "mat-nav-list a.mat-mdc-list-item, .mat-mdc-list-item, "
    "mat-expansion-panel a, mat-nav-list a, .sidebar a, aside a"
)
MAIN_CONTENT_SELECTORS = (
    ".doc-sidenav-content .left-container",
    ".left-container",
    "mat-sidenav-content",
    "main",
)


@dataclass
class SidebarItem:
    """A documentation entry discovered in the portal sidebar or product list."""

    group: str
    title: str
    index: int
    product_id: Optional[str] = None
    version: str = "1.0"


@dataclass
class PortalSessionCapture:
    """Passively captured auth headers and product catalog from the live tab."""

    auth_header: str = ""
    country_header: str = "KE"
    products_by_name: dict[str, dict[str, Any]] = field(default_factory=dict)

    def attach(self, page: Page) -> None:
        page.on("request", self._on_request)
        page.on("response", self._on_response)

    def _on_request(self, request) -> None:
        if "/portal-bff/" not in request.url:
            return
        headers = request.headers
        auth = headers.get("authorization") or headers.get("Authorization")
        if auth and auth.lower().startswith("bearer "):
            self.auth_header = auth
        country = headers.get("x-country") or headers.get("X-Country")
        if country:
            self.country_header = country

    def _on_response(self, response) -> None:
        if "/portal-bff/" not in response.url or response.status != 200:
            return
        content_type = response.headers.get("content-type", "")
        if "json" not in content_type.lower():
            return
        try:
            body = response.json()
        except Exception:
            return
        self._extract_products_from_json(body)

    def _extract_products_from_json(self, obj: Any) -> None:
        """Walk API JSON responses to harvest product IDs, names, and versions."""
        if isinstance(obj, list):
            for entry in obj:
                self._extract_products_from_json(entry)
        elif isinstance(obj, dict):
            name = obj.get("name") or obj.get("product_name") or obj.get("productName")
            pid = obj.get("id") or obj.get("product_id") or obj.get("productId")
            version = obj.get("version") or obj.get("latest_version") or "1.0"
            if isinstance(name, str) and name.strip() and pid is not None:
                key = name.strip().lower()
                if key not in self.products_by_name:
                    self.products_by_name[key] = {
                        "id": str(pid),
                        "name": name.strip(),
                        "version": str(version),
                    }
            for val in obj.values():
                if isinstance(val, (dict, list)):
                    self._extract_products_from_json(val)


def install_login_helpers(context: BrowserContext) -> None:
    """Install the targeted loginPass paste helper on a Playwright context."""
    context.add_init_script(PASSWORD_PASTE_FIX_SCRIPT)


def is_authenticated_on_docs(page: Page) -> bool:
    """Return True if the active tab is logged in and showing documentation."""
    url = page.url.lower()
    if "/login" in url or "/signup" in url or "/register" in url:
        return False
    if "/documentation" not in url:
        return False

    try:
        if page.locator(SIDEBAR_LINK_SELECTOR).count() > 0:
            return True
        return page.locator(SIDEBAR_PANEL_SELECTOR).count() > 0
    except Exception:
        return False


def wait_for_manual_login(
    page: Page,
    portal_url: str,
    capture: PortalSessionCapture,
) -> Page:
    """Open the portal and wait for manual login + OTP with an auth check."""
    capture.attach(page)
    logger.info("Opening %s", portal_url)
    page.goto(portal_url, wait_until="domcontentloaded", timeout=60_000)

    print(
        "\n"
        "====================================================================\n"
        "  1. Log in to the Airtel Developer Portal in the browser window\n"
        "     (password paste is enabled on the password field; OTP works\n"
        "     normally).\n"
        "  2. Keep everything in the SAME browser tab (or navigate to\n"
        "     Documentation).\n"
        "====================================================================\n"
    )

    while True:
        input("Press Enter here once you are logged in... ")

        for open_page in page.context.pages:
            if is_authenticated_on_docs(open_page):
                if open_page is not page:
                    capture.attach(open_page)
                logger.info("Authenticated session verified at: %s", open_page.url)
                return open_page

        url = page.url.lower()
        if "/login" not in url and "/signup" not in url and "/documentation" not in url:
            logger.info("Logged in at %s — navigating to %s", page.url, portal_url)
            page.goto(portal_url, wait_until="domcontentloaded", timeout=60_000)
            page.wait_for_timeout(1_500)
            if is_authenticated_on_docs(page):
                logger.info("Authenticated session verified at: %s", page.url)
                return page

        print(
            f"[warn] Current tab ({page.url}) does not appear to be an "
            "authenticated Documentation page yet.\n"
            "       Please finish logging in (or navigate to Documentation) "
            "and press Enter again."
        )


def _clean_sidebar_label(raw: str) -> str:
    """Strip Material Icon ligature text (e.g. 'expand_more') from labels."""
    lines = [line.strip() for line in raw.splitlines() if line.strip()]
    filtered = [
        line
        for line in lines
        if line.lower()
        not in ("expand_more", "expand_less", "keyboard_arrow_down", "keyboard_arrow_up")
    ]
    return " ".join(filtered).strip()


def discover_sidebar_items(
    page: Page,
    capture: PortalSessionCapture,
    section_filters: Optional[list[str]] = None,
) -> list[SidebarItem]:
    """Discover all documentation sections from the sidebar + captured product list."""
    items: list[SidebarItem] = []
    seen: set[str] = set()

    links = page.locator(SIDEBAR_LINK_SELECTOR)
    for i in range(links.count()):
        try:
            title = _clean_sidebar_label(links.nth(i).inner_text(timeout=1_000))
        except Exception:
            continue
        if not title:
            continue
        key = title.lower()
        if key in seen:
            continue
        seen.add(key)

        meta = capture.products_by_name.get(key)
        items.append(
            SidebarItem(
                group="",
                title=title,
                index=len(items),
                product_id=meta["id"] if meta else None,
                version=meta["version"] if meta else "1.0",
            )
        )

    if section_filters:
        lowered = [f.strip().lower() for f in section_filters if f.strip()]
        items = [
            item
            for item in items
            if any(
                f in item.title.lower() or f in item.group.lower()
                for f in lowered
            )
        ]

    return items


def _ensure_auth_header(page: Page, capture: PortalSessionCapture) -> None:
    """Ensure we have captured the tab's Bearer token (clicking once if needed)."""
    if capture.auth_header:
        return

    # Check common storage keys first.
    token = page.evaluate(
        """() => {
            for (const store of [window.sessionStorage, window.localStorage]) {
                for (let i = 0; i < store.length; i++) {
                    const k = store.key(i);
                    const v = store.getItem(k) || '';
                    if (v.startsWith('eyJ') && v.split('.').length === 3) {
                        return v;
                    }
                    try {
                        const parsed = JSON.parse(v);
                        if (parsed && typeof parsed.access_token === 'string') {
                            return parsed.access_token;
                        }
                        if (parsed && typeof parsed.token === 'string') {
                            return parsed.token;
                        }
                    } catch (_) {}
                }
            }
            return '';
        }"""
    )
    if token:
        capture.auth_header = f"Bearer {token}"
        logger.debug("Recovered Bearer token from browser storage.")
        return

    # Trigger one sidebar click so Angular makes an authenticated /portal-bff/ call.
    logger.debug("Triggering one sidebar click to capture Authorization header...")
    try:
        page.locator(SIDEBAR_LINK_SELECTOR).nth(1).click(force=True, timeout=5_000)
        page.wait_for_timeout(1_500)
    except Exception:
        pass


def _extract_dom_fallback(page: Page) -> str:
    for selector in MAIN_CONTENT_SELECTORS:
        loc = page.locator(selector)
        if loc.count() == 0:
            continue
        try:
            html = loc.first.inner_html(timeout=3_000)
            if html and len(html.strip()) > 20:
                return html
        except Exception:
            continue
    return ""


def _build_doc_api_urls(origin: str, item: SidebarItem) -> list[str]:
    """Build candidate API URLs for a sidebar item (by product_id and by name)."""
    ver = quote(item.version or "1.0")
    urls: list[str] = []
    if item.product_id:
        urls.append(
            f"{origin}/portal-bff/v1/product-documentation"
            f"?product_id={quote(item.product_id)}&version={ver}&type=JSON"
        )
    urls.append(
        f"{origin}/portal-bff/v1/product-documentation"
        f"?name={quote(item.title)}&version={ver}&type=JSON"
    )
    return urls


def fetch_all_sections(
    page: Page,
    items: list[SidebarItem],
    capture: PortalSessionCapture,
    delay_seconds: float = 2.2,
    concurrency: int = 3,
    retries: int = 3,
    debug_dir: Optional[Path] = None,
) -> list[DocSection]:
    """Fetch all sections via in-tab API requests with bounded concurrency & retries."""
    if debug_dir:
        debug_dir.mkdir(parents=True, exist_ok=True)
        logger.info("Saving raw debug captures to %s", debug_dir)

    _ensure_auth_header(page, capture)
    if not capture.auth_header:
        logger.warning(
            "Could not capture Authorization Bearer token; API requests may return 401."
        )

    origin = re.match(r"^(https?://[^/]+)", page.url)
    base_origin = origin.group(1) if origin else "https://developers.airtelkenya.com"

    tasks = [
        {
            "index": idx,
            "title": item.title,
            "group": item.group,
            "version": item.version or "1.0",
            "urls": _build_doc_api_urls(base_origin, item),
        }
        for idx, item in enumerate(items)
    ]

    logger.info(
        "Fetching %d section(s) via API (concurrency=%d, pace=%.1fs, retries=%d)...",
        len(tasks),
        concurrency,
        delay_seconds,
        retries,
    )
    logger.info(
        "Keep the browser window/tab open until all downloads complete — "
        "API requests run inside your authenticated tab."
    )

    completed_count = 0
    total_count = len(tasks)

    def _on_progress(title: str, ok: bool, detail: str) -> None:
        nonlocal completed_count
        completed_count += 1
        status = "ok" if ok else "warn"
        logger.info(
            "[%d/%d] [%s] %s — %s",
            completed_count,
            total_count,
            status,
            title,
            detail,
        )

    try:
        page.expose_function("__airtelDocsProgress", _on_progress)
    except Exception:
        # Already exposed on this page from an earlier call.
        pass

    results: list[dict[str, Any]] = page.evaluate(
        """async ({ tasks, authHeader, country, concurrency, paceMs, maxRetries, origin }) => {
            let currentAuth = authHeader;
            let refreshPromise = null;
            let nextSlotTime = Date.now();

            async function waitSlot() {
                const now = Date.now();
                const scheduled = Math.max(now, nextSlotTime);
                nextSlotTime = scheduled + paceMs;
                const waitMs = scheduled - now;
                if (waitMs > 0) {
                    await new Promise((r) => setTimeout(r, waitMs));
                }
            }

            async function tryRefreshToken(failedAuth) {
                if (currentAuth && currentAuth !== failedAuth) {
                    return true;
                }
                if (refreshPromise) {
                    return await refreshPromise;
                }
                refreshPromise = (async () => {
                    try {
                        const res = await fetch(`${origin}/portal-bff/v1/users/refreshToken`, {
                            method: 'POST',
                            credentials: 'include',
                            headers: {
                                'Accept': 'application/json, text/plain, */*',
                                'x-country': country,
                            },
                        });
                        if (!res.ok) return false;
                        const data = await res.json();
                        const newToken =
                            data?.data?.access_token ||
                            data?.access_token ||
                            data?.token ||
                            '';
                        if (newToken) {
                            currentAuth = `Bearer ${newToken}`;
                            return true;
                        }
                    } catch (_) {}
                    return false;
                })().finally(() => {
                    refreshPromise = null;
                });
                return await refreshPromise;
            }

            async function fetchWithRetry(url) {
                let lastErr = '';
                let authRefreshed = false;
                for (let attempt = 1; attempt <= maxRetries; attempt++) {
                    await waitSlot();
                    try {
                        const requestAuth = currentAuth;
                        const headers = {
                            'Accept': 'application/json, text/plain, */*',
                            'x-country': country,
                        };
                        if (requestAuth) {
                            headers['Authorization'] = requestAuth;
                        }
                        const res = await fetch(url, {
                            method: 'GET',
                            credentials: 'include',
                            headers,
                        });
                        if (res.status === 401) {
                            if (!authRefreshed) {
                                const refreshed = await tryRefreshToken(requestAuth);
                                if (refreshed) {
                                    authRefreshed = true;
                                    attempt--;
                                    continue;
                                }
                            }
                            return { ok: false, status: 401, error: 'Unauthorized (401)' };
                        }
                        if (res.status === 429 || res.status >= 500) {
                            lastErr = `HTTP ${res.status}`;
                            await new Promise((r) => setTimeout(r, 1500 * attempt));
                            continue;
                        }
                        if (!res.ok) {
                            return { ok: false, status: res.status, error: `HTTP ${res.status}` };
                        }
                        const json = await res.json();
                        return { ok: true, status: res.status, url, body: json };
                    } catch (err) {
                        lastErr = String(err);
                        await new Promise((r) => setTimeout(r, 1500 * attempt));
                    }
                }
                return { ok: false, status: 0, error: lastErr || 'Failed after retries' };
            }

            const outputs = new Array(tasks.length);
            let cursor = 0;

            async function worker() {
                while (true) {
                    const idx = cursor++;
                    if (idx >= tasks.length) return;
                    const task = tasks[idx];
                    let finalRes = { ok: false, status: 0, error: 'No candidate URLs' };
                    for (const url of task.urls) {
                        const res = await fetchWithRetry(url);
                        if (res.ok && res.body && res.body.data && res.body.data.data) {
                            finalRes = res;
                            break;
                        }
                        finalRes = res;
                    }
                    outputs[idx] = { task, result: finalRes };
                    if (typeof window.__airtelDocsProgress === 'function') {
                        const inner = finalRes?.body?.data?.data || {};
                        const epCount = Array.isArray(inner.apis) ? inner.apis.length : 0;
                        const detail = finalRes.ok
                            ? `${epCount} endpoint(s)`
                            : (finalRes.error || 'failed');
                        try {
                            await window.__airtelDocsProgress(task.title, !!finalRes.ok, detail);
                        } catch (_) {}
                    }
                }
            }

            const workerCount = Math.max(1, Math.min(concurrency, tasks.length));
            await Promise.all(Array.from({ length: workerCount }, () => worker()));
            return outputs;
        }""",
        {
            "tasks": tasks,
            "authHeader": capture.auth_header,
            "country": capture.country_header,
            "concurrency": max(1, concurrency),
            "paceMs": max(200, int(delay_seconds * 1000)),
            "maxRetries": max(1, retries),
            "origin": base_origin,
        },
    )

    sections: list[DocSection] = []
    used_slugs: set[str] = set()

    for entry in results:
        task = entry["task"]
        res = entry["result"]
        title = task["title"]
        group = task["group"]
        version = task["version"]

        base_slug = slugify(f"{group}-{title}" if group and group != title else title)
        slug = base_slug
        counter = 2
        while slug in used_slugs:
            slug = f"{base_slug}-{counter}"
            counter += 1
        used_slugs.add(slug)

        doc_url = f"{base_origin}/documentation/{slugify(title)}/{version}"

        if res.get("ok") and isinstance(res.get("body"), dict):
            payload = res["body"]
            data_env = payload.get("data")
            inner = data_env.get("data", {}) if isinstance(data_env, dict) else {}
            api_count = len(inner.get("apis") or []) if isinstance(inner, dict) else 0
            html_count = len(inner.get("html") or []) if isinstance(inner, dict) else 0
            logger.info(
                "[ok] %s -> %d endpoint(s), %d HTML block(s)",
                title,
                api_count,
                html_count,
            )
            if debug_dir:
                (debug_dir / f"{slug}.json").write_text(
                    json.dumps({"url": res.get("url"), "body": payload}, indent=2),
                    encoding="utf-8",
                )
            sections.append(
                DocSection(
                    title=title,
                    slug=slug,
                    url=doc_url,
                    group=group,
                    version=version,
                    api_payload=payload,
                    api_url=str(res.get("url") or ""),
                )
            )
        else:
            logger.warning(
                "[warn] API fetch failed for '%s' (%s); trying DOM fallback...",
                title,
                res.get("error", "unknown error"),
            )
            body_html = ""
            try:
                page.goto(doc_url, wait_until="domcontentloaded", timeout=20_000)
                page.wait_for_timeout(1_500)
                body_html = _extract_dom_fallback(page)
            except Exception as exc:
                logger.warning("  DOM fallback failed for '%s': %s", title, exc)

            if body_html:
                sections.append(
                    DocSection(
                        title=title,
                        slug=slug,
                        url=doc_url,
                        body_html=body_html,
                        group=group,
                        version=version,
                    )
                )

    return sections
