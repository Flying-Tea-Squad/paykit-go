#!/usr/bin/env python3
"""CLI entry point for downloading Airtel Developer Portal documentation offline."""

from __future__ import annotations

import argparse
import logging
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright

from browser import launch_browser
from markdown import write_index_from_directory, write_section_file
from portal import (
    DEFAULT_PORTAL_URL,
    PortalSessionCapture,
    discover_sidebar_items,
    fetch_all_sections,
    install_login_helpers,
    wait_for_manual_login,
)

DEFAULT_OUTPUT_DIR = Path(".reference/airtel-docs")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="airtel-docs",
        description=(
            "Download official Airtel Developer Portal documentation to clean, "
            "offline Markdown files (including all language code examples)."
        ),
    )
    parser.add_argument(
        "--browser",
        default="auto",
        choices=("auto", "chromium", "firefox", "webkit"),
        help=(
            "Browser engine to launch. 'auto' (default) detects your OS default "
            "browser and falls back to Playwright's bundled Chromium."
        ),
    )
    parser.add_argument(
        "--channel",
        default=None,
        help="Optional Playwright browser channel override (e.g. 'chrome', 'msedge').",
    )
    parser.add_argument(
        "-o",
        "--output",
        type=Path,
        default=DEFAULT_OUTPUT_DIR,
        help=f"Directory to save Markdown files (default: {DEFAULT_OUTPUT_DIR}).",
    )
    parser.add_argument(
        "--section",
        action="append",
        default=None,
        help=(
            "Filter to sections matching this substring (case-insensitive). "
            "Can be passed multiple times."
        ),
    )
    parser.add_argument(
        "--country",
        default="",
        help="Optional country label recorded in INDEX.md (e.g. 'KE').",
    )
    parser.add_argument(
        "--delay",
        type=float,
        default=2.2,
        help=(
            "Minimum interval in seconds between API request launches to stay "
            "under the portal's 30 req/min rate limit (default: 2.2)."
        ),
    )
    parser.add_argument(
        "--concurrency",
        type=int,
        default=3,
        help="Maximum concurrent API requests inside the browser tab (default: 3).",
    )
    parser.add_argument(
        "--retries",
        type=int,
        default=3,
        help="Automatic retry attempts per section on transient errors (default: 3).",
    )
    parser.add_argument(
        "--url",
        default=DEFAULT_PORTAL_URL,
        help=f"Starting portal URL (default: {DEFAULT_PORTAL_URL}).",
    )
    parser.add_argument(
        "-v",
        "--verbose",
        action="store_true",
        help="Enable verbose DEBUG logging on the command line.",
    )
    parser.add_argument(
        "--debug-dir",
        type=Path,
        default=None,
        help=(
            "Optional directory to save raw HTML/JSON responses and run.log "
            "for debugging extraction."
        ),
    )
    return parser


def _configure_logging(verbose: bool, debug_dir: Path | None) -> None:
    handlers: list[logging.Handler] = [logging.StreamHandler(sys.stdout)]
    if debug_dir:
        debug_dir.mkdir(parents=True, exist_ok=True)
        handlers.append(logging.FileHandler(debug_dir / "run.log", encoding="utf-8"))

    logging.basicConfig(
        level=logging.DEBUG if verbose else logging.INFO,
        format="%(asctime)s [%(levelname)s] %(message)s",
        datefmt="%H:%M:%S",
        handlers=handlers,
    )


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    _configure_logging(verbose=args.verbose, debug_dir=args.debug_dir)
    logger = logging.getLogger("airtel_docs.cli")

    output_dir: Path = args.output
    output_dir.mkdir(parents=True, exist_ok=True)

    with sync_playwright() as playwright:
        browser = launch_browser(
            playwright,
            browser=args.browser,
            channel=args.channel,
        )
        context = browser.new_context(no_viewport=True)
        install_login_helpers(context)
        page = context.new_page()
        capture = PortalSessionCapture()

        try:
            page = wait_for_manual_login(page, args.url, capture)

            items = discover_sidebar_items(
                page,
                capture=capture,
                section_filters=args.section,
            )
            if not items:
                logger.warning("No documentation sections were discovered in the sidebar.")
                return 1

            logger.info("Discovered %d section(s) to download.", len(items))
            sections = fetch_all_sections(
                page,
                items=items,
                capture=capture,
                delay_seconds=args.delay,
                concurrency=args.concurrency,
                retries=args.retries,
                debug_dir=args.debug_dir,
            )

            if not sections:
                logger.error("Failed to download any documentation sections.")
                return 1

            written: list[tuple] = []
            for section in sections:
                filename = write_section_file(output_dir, section)
                written.append((section, filename))

            index_path = write_index_from_directory(
                output_dir,
                portal_url=args.url,
                country=args.country,
            )

            logger.info(
                "Saved %d Markdown file(s) and %s to %s",
                len(written),
                index_path,
                output_dir,
            )
            return 0
        finally:
            browser.close()


if __name__ == "__main__":
    raise SystemExit(main())
