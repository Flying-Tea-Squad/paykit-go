# Airtel Developer Portal Offline Docs Downloader

A small, modular Python 3 utility for saving the official Airtel Developer Portal documentation (`https://developers.airtelkenya.com/`) into clean, offline Markdown files—including all language code examples (Shell, Python, JavaScript, Java, PHP, Ruby, etc.)—for local human reading and AI agent reference.

> **Important**: The downloaded documentation is gated behind an Airtel Developer account and is **gitignored** under `.reference/` by default. Do not commit downloaded Airtel documentation to the repository.

## Quick Start (with Mise)

Run from the repository root:

```bash
mise run docs:airtel
```

Mise manages `python3`, automatically sets up `scripts/airtel-docs/.venv` with dependencies on first run, and forwards any extra flags:

```bash
mise run docs:airtel -- --country KE --section Authorization
```

## Manual Setup (without Mise)

```bash
python3 -m venv scripts/airtel-docs/.venv
source scripts/airtel-docs/.venv/bin/activate
pip install -r scripts/airtel-docs/requirements.txt
playwright install chromium
python3 scripts/airtel-docs/cli.py
```

_(If you use `--browser firefox` or `--browser webkit`, install that engine via `playwright install firefox` or `playwright install webkit`.)_

## How It Works

1. Your default browser opens to the Airtel Developer Portal in a single tab.
2. Log in normally (including the email OTP verification) and make sure you are on the **Documentation** page with your desired country/language selected.
3. Return to the terminal and press **Enter**. The script verifies that the tab is authenticated and downloads all sidebar sections into `.reference/airtel-docs/` with an `INDEX.md` overview.

### Common Options

| Flag              | Default                                                                | Description                                                                                              |
| ----------------- | ---------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `--browser`       | `auto`                                                                 | `auto` (OS default browser with Chromium fallback), `chromium`, `firefox`, or `webkit`                   |
| `--channel`       | _(none)_                                                               | Optional Playwright channel override (e.g. `chrome`, `msedge`)                                           |
| `-o`, `--output`  | `.reference/airtel-docs`                                               | Destination directory for generated Markdown files                                                       |
| `--section`       | _(all)_                                                                | Filter by substring (case-insensitive); repeatable (e.g. `--section Collection --section Authorization`) |
| `--country`       | _(none)_                                                               | Optional country label recorded in `INDEX.md` (e.g. `KE`)                                                |
| `--delay`         | `2.2`                                                                  | Minimum interval (seconds) between API request launches (stays under Kong's 30 req/min limit)            |
| `--concurrency`   | `3`                                                                    | Maximum concurrent in-tab API requests                                                                   |
| `--retries`       | `3`                                                                    | Automatic retry attempts per section on transient network/5xx/429 errors                                 |
| `-v`, `--verbose` | _(off)_                                                                | Enable verbose `DEBUG` logging on the command line                                                       |
| `--debug-dir`     | _(none)_                                                               | Optional directory to save raw API JSON responses and `run.log` for debugging                            |
| `--url`           | `https://developers.airtelkenya.com/documentation/getting-started/1.0` | Starting portal URL                                                                                      |

## Module Layout

- `bootstrap.py` — Cross-platform `.venv` setup and task runner for Mise
- `cli.py` — CLI argument parsing and orchestration
- `browser.py` — OS default browser detection and Playwright launch helper
- `portal.py` — Single-tab Playwright automation, login verification, sidebar discovery, and throttled extraction
- `markdown.py` — HTML-to-Markdown conversion, multi-language code block formatting, and `INDEX.md` generation
- `test_airtel_docs.py` — Unit tests (`mise run docs:airtel:test` or `python3 -m unittest discover -s scripts/airtel-docs`)
