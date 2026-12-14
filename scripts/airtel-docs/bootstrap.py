#!/usr/bin/env python3
"""Cross-platform virtualenv bootstrapper for the Airtel docs downloader."""

from __future__ import annotations

import hashlib
import os
import shutil
import subprocess
import sys
import venv
from pathlib import Path


def get_venv_python(venv_dir: Path, is_windows: bool | None = None) -> Path:
    """Return the platform-appropriate Python executable path inside a venv."""
    win = (os.name == "nt") if is_windows is None else is_windows
    if win:
        return venv_dir / "Scripts" / "python.exe"
    return venv_dir / "bin" / "python"


def _file_sha256(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def ensure_venv(script_dir: Path, install_browser: bool = False) -> Path:
    """Create or sync the local .venv and optionally install Playwright Chromium.

    Fails fast on setup errors and removes a newly created .venv if initial
    provisioning fails so callers are never left with a half-configured environment.
    """
    venv_dir = script_dir / ".venv"
    req_file = script_dir / "requirements.txt"
    req_stamp = venv_dir / ".requirements.sha256"
    browser_stamp = venv_dir / ".chromium.installed"
    venv_python = get_venv_python(venv_dir)

    created = False
    try:
        if not venv_python.exists():
            created = not venv_dir.exists()
            venv.create(venv_dir, with_pip=True)

        req_hash = _file_sha256(req_file)
        current_req_hash = (
            req_stamp.read_text(encoding="utf-8").strip()
            if req_stamp.exists()
            else ""
        )
        if current_req_hash != req_hash:
            subprocess.run(
                [str(venv_python), "-m", "pip", "install", "-q", "-r", str(req_file)],
                check=True,
            )
            req_stamp.write_text(req_hash, encoding="utf-8")

        if install_browser:
            current_browser_hash = (
                browser_stamp.read_text(encoding="utf-8").strip()
                if browser_stamp.exists()
                else ""
            )
            if current_browser_hash != req_hash:
                subprocess.run(
                    [str(venv_python), "-m", "playwright", "install", "chromium"],
                    check=True,
                )
                browser_stamp.write_text(req_hash, encoding="utf-8")
    except Exception:
        if created:
            shutil.rmtree(venv_dir, ignore_errors=True)
        raise

    return venv_python


def main(argv: list[str] | None = None) -> int:
    args = list(sys.argv[1:] if argv is None else argv)
    if not args or args[0] not in {"run", "test"}:
        sys.stderr.write("Usage: bootstrap.py <run|test> [args...]\n")
        return 2

    mode = args[0]
    extra_args = args[1:]
    script_dir = Path(__file__).resolve().parent

    venv_python = ensure_venv(script_dir, install_browser=(mode == "run"))

    if mode == "run":
        cmd = [str(venv_python), str(script_dir / "cli.py"), *extra_args]
    else:
        cmd = [
            str(venv_python),
            "-m",
            "unittest",
            "discover",
            "-s",
            str(script_dir),
            "-v",
            *extra_args,
        ]

    return subprocess.run(cmd, check=False).returncode


if __name__ == "__main__":
    raise SystemExit(main())
