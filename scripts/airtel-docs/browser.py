"""Browser detection and Playwright launch helpers.

Supports launching the user's OS default browser (``auto``) when possible,
with explicit overrides for Playwright engines (``chromium``, ``firefox``,
``webkit``) and channels (``chrome``, ``msedge``, etc.).
"""

from __future__ import annotations

import platform
import shutil
import subprocess
import sys
from dataclasses import dataclass
from typing import TYPE_CHECKING, Optional

if TYPE_CHECKING:
    from playwright.sync_api import Browser, Playwright


@dataclass(frozen=True)
class BrowserSpec:
    """Resolved Playwright browser engine and optional system channel."""

    engine: str  # "chromium", "firefox", or "webkit"
    channel: Optional[str] = None  # e.g. "chrome", "msedge"


def _detect_linux_default() -> Optional[str]:
    """Return the default browser desktop entry on Linux via xdg-settings."""
    if not shutil.which("xdg-settings"):
        return None
    try:
        out = subprocess.check_output(
            ["xdg-settings", "get", "default-web-browser"],
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=3,
        ).strip()
        return out.lower() or None
    except Exception:
        return None


def _detect_macos_default() -> Optional[str]:
    """Return the default HTTP handler bundle ID on macOS."""
    try:
        out = subprocess.check_output(
            [
                "defaults",
                "read",
                "com.apple.LaunchServices/com.apple.launchservices.secure",
                "LSHandlers",
            ],
            stderr=subprocess.DEVNULL,
            text=True,
            timeout=3,
        ).lower()
        for line in out.splitlines():
            if "lsbundleroleall" in line or "lsurlscheme" in line:
                continue
            for token in ("chrome", "firefox", "safari", "edge", "brave"):
                if token in line:
                    return token
        return None
    except Exception:
        return None


def _detect_windows_default() -> Optional[str]:
    """Return the default HTTP ProgId on Windows via the registry."""
    try:
        import winreg  # type: ignore[import-not-found]

        key_path = (
            r"Software\Microsoft\Windows\Shell\Associations"
            r"\UrlAssociations\http\UserChoice"
        )
        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, key_path) as key:
            prog_id, _ = winreg.QueryValueEx(key, "ProgId")
            return str(prog_id).lower()
    except Exception:
        return None


def map_os_browser_to_spec(detected: Optional[str]) -> BrowserSpec:
    """Map an OS browser identifier string to a Playwright BrowserSpec."""
    if not detected:
        return BrowserSpec(engine="chromium")

    name = detected.lower()
    if "firefox" in name:
        return BrowserSpec(engine="firefox")
    if "safari" in name:
        return BrowserSpec(engine="webkit")
    if "edge" in name or "msedge" in name:
        return BrowserSpec(engine="chromium", channel="msedge")
    if "chrome" in name:
        return BrowserSpec(engine="chromium", channel="chrome")
    if "chromium" in name:
        return BrowserSpec(engine="chromium")
    return BrowserSpec(engine="chromium")


def resolve_browser_spec(
    browser: str = "auto",
    channel: Optional[str] = None,
) -> BrowserSpec:
    """Resolve CLI ``--browser`` and ``--channel`` flags to a BrowserSpec."""
    normalized = browser.strip().lower()
    if normalized != "auto":
        if normalized not in ("chromium", "firefox", "webkit"):
            raise ValueError(
                f"Unsupported browser '{browser}'. "
                "Choose from: auto, chromium, firefox, webkit."
            )
        return BrowserSpec(engine=normalized, channel=channel)

    system = platform.system()
    detected: Optional[str] = None
    if system == "Linux":
        detected = _detect_linux_default()
    elif system == "Darwin":
        detected = _detect_macos_default()
    elif system == "Windows":
        detected = _detect_windows_default()

    spec = map_os_browser_to_spec(detected)
    if channel:
        return BrowserSpec(engine=spec.engine, channel=channel)
    return spec


def launch_browser(
    playwright: Playwright,
    browser: str = "auto",
    channel: Optional[str] = None,
) -> Browser:
    """Launch a visible Playwright browser with graceful system/bundled fallbacks."""
    primary = resolve_browser_spec(browser=browser, channel=channel)

    candidates: list[BrowserSpec] = [primary]
    for fallback in (
        BrowserSpec(engine="chromium", channel="chrome"),
        BrowserSpec(engine="chromium", channel="msedge"),
        BrowserSpec(engine="chromium", channel=None),
    ):
        if fallback not in candidates:
            candidates.append(fallback)

    last_exc: Optional[Exception] = None
    for idx, spec in enumerate(candidates):
        launcher = getattr(playwright, spec.engine)
        launch_kwargs: dict = {"headless": False}
        if spec.channel:
            launch_kwargs["channel"] = spec.channel

        try:
            if idx > 0:
                label = f"{spec.engine} ({spec.channel})" if spec.channel else spec.engine
                print(f"[info] Falling back to {label}.", file=sys.stderr)
            return launcher.launch(**launch_kwargs)
        except Exception as exc:
            last_exc = exc
            label = f"{spec.engine} ({spec.channel})" if spec.channel else spec.engine
            print(f"[warn] Could not launch {label}: {exc}", file=sys.stderr)

    assert last_exc is not None
    raise last_exc
