"""Unit tests for the Airtel Developer Portal offline docs downloader."""

from __future__ import annotations

import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path
from unittest import mock

# Allow running via `python3 -m unittest discover -s scripts/airtel-docs`.
SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

import bootstrap
import browser as browser_mod
import cli as cli_mod
from browser import BrowserSpec, launch_browser, map_os_browser_to_spec, resolve_browser_spec
from markdown import (
    DocSection,
    html_to_markdown,
    render_index_markdown,
    render_section_markdown,
    slugify,
    write_index_from_directory,
    write_section_file,
)
from portal import (
    PortalSessionCapture,
    SidebarItem,
    _build_doc_api_urls,
    _clean_sidebar_label,
    discover_sidebar_items,
    fetch_all_sections,
)


class TestBrowserResolution(unittest.TestCase):
    def test_map_os_browser_to_spec(self) -> None:
        self.assertEqual(
            map_os_browser_to_spec("google-chrome.desktop"),
            BrowserSpec(engine="chromium", channel="chrome"),
        )
        self.assertEqual(
            map_os_browser_to_spec("firefox.desktop"),
            BrowserSpec(engine="firefox"),
        )
        self.assertEqual(
            map_os_browser_to_spec("microsoft-edge.desktop"),
            BrowserSpec(engine="chromium", channel="msedge"),
        )
        self.assertEqual(
            map_os_browser_to_spec("safari"),
            BrowserSpec(engine="webkit"),
        )
        self.assertEqual(
            map_os_browser_to_spec(None),
            BrowserSpec(engine="chromium"),
        )

    def test_resolve_explicit_browser(self) -> None:
        self.assertEqual(
            resolve_browser_spec("firefox"),
            BrowserSpec(engine="firefox", channel=None),
        )
        self.assertEqual(
            resolve_browser_spec("chromium", channel="chrome"),
            BrowserSpec(engine="chromium", channel="chrome"),
        )

    def test_resolve_invalid_browser_raises(self) -> None:
        with self.assertRaises(ValueError):
            resolve_browser_spec("opera")

    def test_resolve_auto_browser_per_os(self) -> None:
        with mock.patch.object(browser_mod.platform, "system", return_value="Linux"), mock.patch.object(
            browser_mod, "_detect_linux_default", return_value="firefox.desktop"
        ):
            self.assertEqual(resolve_browser_spec("auto"), BrowserSpec(engine="firefox"))

        with mock.patch.object(browser_mod.platform, "system", return_value="Darwin"), mock.patch.object(
            browser_mod, "_detect_macos_default", return_value="safari"
        ):
            self.assertEqual(resolve_browser_spec("auto"), BrowserSpec(engine="webkit"))

        with mock.patch.object(browser_mod.platform, "system", return_value="Windows"), mock.patch.object(
            browser_mod, "_detect_windows_default", return_value="msedgehtm"
        ):
            self.assertEqual(
                resolve_browser_spec("auto"),
                BrowserSpec(engine="chromium", channel="msedge"),
            )
            self.assertEqual(
                resolve_browser_spec("auto", channel="chrome"),
                BrowserSpec(engine="chromium", channel="chrome"),
            )

    def test_launch_browser_fallback_order(self) -> None:
        pw = mock.MagicMock()
        sentinel_browser = object()
        calls: list[tuple[str, dict]] = []

        def _firefox_launch(**kwargs):
            calls.append(("firefox", kwargs))
            raise RuntimeError("firefox missing")

        def _chromium_launch(**kwargs):
            calls.append(("chromium", kwargs))
            if kwargs.get("channel") == "chrome":
                raise RuntimeError("chrome missing")
            return sentinel_browser

        pw.firefox.launch.side_effect = _firefox_launch
        pw.chromium.launch.side_effect = _chromium_launch

        with mock.patch.object(
            browser_mod, "resolve_browser_spec", return_value=BrowserSpec(engine="firefox")
        ):
            launched = launch_browser(pw, browser="auto")

        self.assertIs(launched, sentinel_browser)
        self.assertEqual(
            calls,
            [
                ("firefox", {"headless": False}),
                ("chromium", {"headless": False, "channel": "chrome"}),
                ("chromium", {"headless": False, "channel": "msedge"}),
            ],
        )


class TestMarkdownRendering(unittest.TestCase):
    def test_slugify(self) -> None:
        self.assertEqual(slugify("Collection-APIs / USSD Push"), "collection-apis-ussd-push")
        self.assertEqual(slugify("   "), "section")

    def test_html_to_markdown_headings_tables_and_lists(self) -> None:
        html = """
        <h1>Overview</h1>
        <p>Use <strong>Bearer</strong> tokens for <code>/auth/oauth2/token</code>.</p>
        <table>
          <tr><th>Field</th><th>Type</th></tr>
          <tr><td>client_id</td><td>string</td></tr>
        </table>
        <ul>
          <li>First item</li>
          <li>Second item</li>
        </ul>
        """
        md = html_to_markdown(html)
        self.assertIn("## Overview", md)
        self.assertIn("**Bearer**", md)
        self.assertIn("`/auth/oauth2/token`", md)
        self.assertIn("| Field | Type |", md)
        self.assertIn("| client_id | string |", md)
        self.assertIn("- First item", md)
        self.assertIn("- Second item", md)

    def test_render_section_with_multi_language_examples(self) -> None:
        section = DocSection(
            title="Authorization",
            slug="authorization",
            url="https://developers.airtelkenya.com/documentation/authorization/1.0",
            body_html="<p>Generate an OAuth2 access token.</p>",
            code_examples={
                "Shell": "curl -X POST https://openapiuat.airtel.africa/auth/oauth2/token",
                "Python": "import requests\nrequests.post('https://openapiuat.airtel.africa/auth/oauth2/token')",
                "Javascript": "fetch('https://openapiuat.airtel.africa/auth/oauth2/token', { method: 'POST' })",
            },
            group="Authorization",
            version="1.0",
        )
        ts = datetime(2026, 12, 8, 12, 0, tzinfo=timezone.utc)
        md = render_section_markdown(section, fetched_at=ts)

        self.assertIn("# Authorization", md)
        self.assertIn("Generate an OAuth2 access token.", md)
        self.assertIn("## Code Examples", md)
        self.assertIn("<summary>Shell</summary>\n\n```bash\ncurl -X POST", md)
        self.assertIn("<summary>Python</summary>\n\n```python\nimport requests", md)
        self.assertIn("<summary>Javascript</summary>\n\n```javascript\nfetch(", md)

    def test_write_section_and_index(self) -> None:
        section = DocSection(
            title="Getting Started",
            slug="getting-started",
            url="https://developers.airtelkenya.com/documentation/getting-started/1.0",
            body_html="<p>Welcome.</p>",
            code_examples={"Shell": "echo ok"},
        )
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp)
            filename = write_section_file(out, section)
            self.assertEqual(filename, "getting-started.md")
            self.assertTrue((out / filename).exists())

            idx = render_index_markdown(
                [(section, filename)],
                portal_url="https://developers.airtelkenya.com/",
                country="KE",
            )
            self.assertIn("[Getting Started](./getting-started.md)", idx)
            self.assertIn("*(examples: Shell)*", idx)
            self.assertIn("**Country**: KE", idx)

    def test_write_index_from_directory_preserves_existing_sections(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp)
            (out / "INDEX.md").write_text("# Old Index\n", encoding="utf-8")
            (out / "authorization.md").write_text("# Authorization\n", encoding="utf-8")
            (out / "kyc.md").write_text("# KYC\n", encoding="utf-8")
            (out / "custom-guide.md").write_text("No heading here.\n", encoding="utf-8")
            index_path = write_index_from_directory(
                out, portal_url="https://developers.airtelkenya.com/", country="KE"
            )
            content = index_path.read_text(encoding="utf-8")
            self.assertIn("[Authorization](./authorization.md)", content)
            self.assertIn("[KYC](./kyc.md)", content)
            self.assertIn("[custom-guide](./custom-guide.md)", content)
            self.assertNotIn("INDEX.md", content)

    def test_render_section_from_api_payload(self) -> None:
        payload = {
            "status_code": "200",
            "data": {
                "data": {
                    "url": "https://openapiuat.airtelkenya.com",
                    "production_url": "https://openapi.airtelkenya.com",
                    "apis": [
                        {
                            "name": "OAuth2",
                            "method": "POST",
                            "path": "/auth/oauth2/token",
                            "description": "Fetch a bearer token.",
                            "parameters": [
                                {
                                    "name": "Content-Type",
                                    "in": "header",
                                    "type": "string",
                                    "required": True,
                                    "x-example": "application/json",
                                    "description": "Media type.",
                                }
                            ],
                            "request_obj": '{"grant_type": "client_credentials"}',
                            "response_obj": '{"access_token": "tok"}',
                            "language_request_json": {
                                "shell": "curl -X POST https://openapiuat.airtelkenya.com/auth/oauth2/token",
                                "python": "import requests",
                            },
                        }
                    ],
                    "errorCodes": [
                        {
                            "code": "DP00800001001",
                            "reason": "Success",
                            "description": "Transaction succeeded.",
                        }
                    ],
                }
            },
        }
        section = DocSection(
            title="Authorization",
            slug="authorization",
            url="https://developers.airtelkenya.com/documentation/authorization/1.0",
            version="1.0",
            api_payload=payload,
        )
        md = render_section_markdown(section)
        self.assertIn("## Base URLs", md)
        self.assertIn("`POST /auth/oauth2/token`", md)
        self.assertIn("| Content-Type | header | string | True | application/json | Media type. |", md)
        self.assertIn("#### Request Example", md)
        self.assertIn('{"grant_type": "client_credentials"}', md)
        self.assertIn("<summary>Shell</summary>\n\n```bash\ncurl -X POST", md)
        self.assertIn("<summary>Python</summary>\n\n```python\nimport requests", md)
        self.assertIn("## Error Codes", md)
        self.assertIn("| DP00800001001 | Success | Transaction succeeded. |", md)

    def test_hoisting_common_fields_and_toc(self) -> None:
        shared_header = {
            "name": "Authorization",
            "in": "header",
            "type": "string",
            "required": True,
            "x-example": "Bearer tok",
            "description": "Bearer token.",
        }
        payload = {
            "data": {
                "data": {
                    "url": "https://openapiuat.airtelkenya.com",
                    "apis": [
                        {
                            "name": "Validate",
                            "method": "POST",
                            "path": "/v2/validate",
                            "parameters": [shared_header],
                            "request_body": [
                                {
                                    "name": "msisdn",
                                    "type": "string",
                                    "required": "mandatory",
                                    "example": "700000000",
                                    "description": "Receiver phone number.",
                                },
                                {
                                    "name": "amount",
                                    "type": "string",
                                    "required": "mandatory",
                                    "example": "100",
                                    "description": "Amount to validate.",
                                },
                            ],
                        },
                        {
                            "name": "Transfer",
                            "method": "POST",
                            "path": "/v2/credit",
                            "parameters": [
                                shared_header,
                                {
                                    "name": "X-Country",
                                    "in": "header",
                                    "type": "string",
                                    "required": True,
                                    "x-example": "KE",
                                    "description": "Country code.",
                                },
                            ],
                            "request_body": [
                                {
                                    "name": "msisdn",
                                    "type": "string",
                                    "required": "mandatory",
                                    "example": "700000000",
                                    "description": "Receiver phone number.",
                                },
                                {
                                    "name": "amount",
                                    "type": "string",
                                    "required": "mandatory",
                                    "example": "100",
                                    "description": "Amount to transfer.",
                                },
                            ],
                        },
                    ],
                }
            }
        }
        section = DocSection(
            title="Remittance-APIs",
            slug="remittance-apis",
            url="https://developers.airtelkenya.com/documentation/remittance-apis/1.0",
            version="1.0",
            api_payload=payload,
        )
        md = render_section_markdown(section)
        # Table of Contents
        self.assertIn("## Contents", md)
        self.assertIn("- [Common Parameters](#common-parameters)", md)
        self.assertIn("- [Common Request Fields](#common-request-fields)", md)
        self.assertIn("- [Validate](#validate)", md)
        self.assertIn("- [Transfer](#transfer)", md)
        # Strict intersection hoisted Authorization & msisdn, but NOT amount (different descriptions)
        self.assertIn("## Common Parameters", md)
        self.assertEqual(md.count("| Authorization | header |"), 1)
        self.assertIn("*(Uses [Common Parameters](#common-parameters))*", md)
        self.assertIn("*(In addition to [Common Parameters](#common-parameters))*", md)
        self.assertEqual(md.count("| msisdn | string |"), 1)
        self.assertIn("Amount to validate.", md)
        self.assertIn("Amount to transfer.", md)

    def test_render_section_custom_tables(self) -> None:
        payload = {
            "data": {
                "data": {
                    "table": [
                        {
                            "name": "References",
                            "schema": [
                                {"key": "country", "type": "text", "label": "Country"},
                                {"key": "currency_code", "type": "text", "label": "Currency Code"},
                                {"key": "isEdit", "type": "isEdit", "label": "Action"},
                            ],
                            "table_data": [
                                {"country": "KENYA", "currency_code": "KES"},
                            ],
                        }
                    ]
                }
            }
        }
        section = DocSection(
            title="References",
            slug="references",
            url="https://developers.airtelkenya.com/documentation/references/1.0",
            version="1.0",
            api_payload=payload,
        )
        md = render_section_markdown(section)
        self.assertIn("## References", md)
        self.assertIn("| Country | Currency Code |", md)
        self.assertIn("| KENYA | KES |", md)
        self.assertNotIn("Action", md)


class TestPortalHelpers(unittest.TestCase):
    def test_session_capture_request_and_response(self) -> None:
        capture = PortalSessionCapture()

        req = mock.MagicMock()
        req.url = "https://developers.airtelkenya.com/portal-bff/v1/products"
        req.headers = {"authorization": "Bearer tok123", "x-country": "UG"}
        capture._on_request(req)
        self.assertEqual(capture.auth_header, "Bearer tok123")
        self.assertEqual(capture.country_header, "UG")

        resp = mock.MagicMock()
        resp.url = "https://developers.airtelkenya.com/portal-bff/v1/products"
        resp.status = 200
        resp.headers = {"content-type": "application/json; charset=utf-8"}
        resp.json.return_value = {
            "data": [
                {"id": 42, "name": "Collection-APIs", "version": "2.0"},
                {"product_id": "99", "product_name": "KYC", "latest_version": "1.1"},
            ]
        }
        capture._on_response(resp)
        self.assertEqual(
            capture.products_by_name["collection-apis"],
            {"id": "42", "name": "Collection-APIs", "version": "2.0"},
        )
        self.assertEqual(
            capture.products_by_name["kyc"],
            {"id": "99", "name": "KYC", "version": "1.1"},
        )

    def test_clean_sidebar_label(self) -> None:
        self.assertEqual(_clean_sidebar_label("expand_more\nCollection-APIs\nkeyboard_arrow_down"), "Collection-APIs")
        self.assertEqual(_clean_sidebar_label("  Authorization  "), "Authorization")

    def test_discover_sidebar_items_dedupes_and_filters(self) -> None:
        capture = PortalSessionCapture(
            products_by_name={
                "authorization": {"id": "10", "name": "Authorization", "version": "1.0"},
                "kyc": {"id": "11", "name": "KYC", "version": "2.0"},
            }
        )
        labels = ["expand_more\nAuthorization", "Authorization", "KYC", "   "]
        links = mock.MagicMock()
        links.count.return_value = len(labels)
        links.nth.side_effect = lambda idx: mock.MagicMock(
            inner_text=mock.MagicMock(return_value=labels[idx])
        )
        page = mock.MagicMock()
        page.locator.return_value = links

        all_items = discover_sidebar_items(page, capture)
        self.assertEqual([i.title for i in all_items], ["Authorization", "KYC"])
        self.assertEqual(all_items[0].product_id, "10")
        self.assertEqual(all_items[1].version, "2.0")

        filtered = discover_sidebar_items(page, capture, section_filters=["kyc"])
        self.assertEqual([i.title for i in filtered], ["KYC"])

    def test_build_doc_api_urls(self) -> None:
        item = SidebarItem(group="", title="Collection APIs", index=0, product_id="42", version="1.0")
        urls = _build_doc_api_urls("https://developers.airtelkenya.com", item)
        self.assertEqual(
            urls,
            [
                "https://developers.airtelkenya.com/portal-bff/v1/product-documentation?product_id=42&version=1.0&type=JSON",
                "https://developers.airtelkenya.com/portal-bff/v1/product-documentation?name=Collection%20APIs&version=1.0&type=JSON",
            ],
        )

    def test_fetch_all_sections_null_data_slug_dedupe_and_dom_fallback(self) -> None:
        capture = PortalSessionCapture(auth_header="Bearer tok", country_header="KE")
        items = [
            SidebarItem(group="", title="Auth", index=0, product_id="1", version="1.0"),
            SidebarItem(group="", title="Auth", index=1, product_id="2", version="1.0"),
            SidebarItem(group="", title="Fallback", index=2, product_id="3", version="1.0"),
            SidebarItem(group="", title="TotalFail", index=3, product_id="4", version="1.0"),
        ]
        page = mock.MagicMock()
        page.url = "https://developers.airtelkenya.com/documentation/getting-started/1.0"
        page.evaluate.return_value = [
            {
                "task": {"title": "Auth", "group": "", "version": "1.0"},
                "result": {"ok": True, "url": "https://example/1", "body": {"data": None}},
            },
            {
                "task": {"title": "Auth", "group": "", "version": "1.0"},
                "result": {
                    "ok": True,
                    "url": "https://example/2",
                    "body": {"data": {"data": {"apis": [{"name": "Token"}]}}},
                },
            },
            {
                "task": {"title": "Fallback", "group": "", "version": "1.0"},
                "result": {"ok": False, "status": 500, "error": "HTTP 500"},
            },
            {
                "task": {"title": "TotalFail", "group": "", "version": "1.0"},
                "result": {"ok": False, "status": 500, "error": "HTTP 500"},
            },
        ]

        # First DOM fallback succeeds, second returns empty string.
        with mock.patch("portal._extract_dom_fallback", side_effect=["<p>Fallback HTML content here</p>", ""]):
            sections = fetch_all_sections(page, items=items, capture=capture)

        self.assertEqual([s.slug for s in sections], ["auth", "auth-2", "fallback"])
        self.assertEqual(sections[0].api_payload, {"data": None})
        self.assertEqual(sections[2].body_html, "<p>Fallback HTML content here</p>")


class TestCLI(unittest.TestCase):
    def test_build_parser_defaults_and_sections(self) -> None:
        parser = cli_mod.build_parser()
        args = parser.parse_args(["--section", "Auth", "--section", "KYC", "--concurrency", "2"])
        self.assertEqual(args.browser, "auto")
        self.assertEqual(args.country, "")
        self.assertEqual(args.section, ["Auth", "KYC"])
        self.assertEqual(args.concurrency, 2)

    def test_main_returns_nonzero_when_no_sections_downloaded(self) -> None:
        fake_pw = mock.MagicMock()
        fake_browser = mock.MagicMock()
        fake_context = mock.MagicMock()
        fake_page = mock.MagicMock()
        fake_browser.new_context.return_value = fake_context
        fake_context.new_page.return_value = fake_page

        cm = mock.MagicMock()
        cm.__enter__.return_value = fake_pw
        cm.__exit__.return_value = False

        with tempfile.TemporaryDirectory() as tmp:
            out_dir = Path(tmp) / "out"
            with mock.patch("playwright.sync_api.sync_playwright", return_value=cm), mock.patch.object(
                cli_mod, "launch_browser", return_value=fake_browser
            ), mock.patch.object(cli_mod, "install_login_helpers"), mock.patch.object(
                cli_mod, "wait_for_manual_login", return_value=fake_page
            ), mock.patch.object(
                cli_mod,
                "discover_sidebar_items",
                return_value=[SidebarItem(group="", title="Auth", index=0)],
            ), mock.patch.object(
                cli_mod, "fetch_all_sections", return_value=[]
            ):
                rc = cli_mod.main(["--output", str(out_dir)])

            self.assertEqual(rc, 1)
            self.assertFalse((out_dir / "INDEX.md").exists())
            fake_browser.close.assert_called_once()

    def test_main_returns_nonzero_when_sidebar_empty(self) -> None:
        fake_pw = mock.MagicMock()
        fake_browser = mock.MagicMock()
        fake_context = mock.MagicMock()
        fake_page = mock.MagicMock()
        fake_browser.new_context.return_value = fake_context
        fake_context.new_page.return_value = fake_page

        cm = mock.MagicMock()
        cm.__enter__.return_value = fake_pw
        cm.__exit__.return_value = False

        with tempfile.TemporaryDirectory() as tmp:
            out_dir = Path(tmp) / "out"
            with mock.patch("playwright.sync_api.sync_playwright", return_value=cm), mock.patch.object(
                cli_mod, "launch_browser", return_value=fake_browser
            ), mock.patch.object(cli_mod, "install_login_helpers"), mock.patch.object(
                cli_mod, "wait_for_manual_login", return_value=fake_page
            ), mock.patch.object(
                cli_mod, "discover_sidebar_items", return_value=[]
            ):
                rc = cli_mod.main(["--output", str(out_dir)])

            self.assertEqual(rc, 1)
            self.assertFalse((out_dir / "INDEX.md").exists())
            fake_browser.close.assert_called_once()

    def test_main_writes_sections_and_index_on_success(self) -> None:
        fake_pw = mock.MagicMock()
        fake_browser = mock.MagicMock()
        fake_context = mock.MagicMock()
        fake_page = mock.MagicMock()
        fake_browser.new_context.return_value = fake_context
        fake_context.new_page.return_value = fake_page

        cm = mock.MagicMock()
        cm.__enter__.return_value = fake_pw
        cm.__exit__.return_value = False

        section = DocSection(
            title="Authorization",
            slug="authorization",
            url="https://developers.airtelkenya.com/documentation/authorization/1.0",
            body_html="<p>Generate an OAuth2 access token.</p>",
        )

        with tempfile.TemporaryDirectory() as tmp:
            out_dir = Path(tmp) / "out"
            with mock.patch("playwright.sync_api.sync_playwright", return_value=cm), mock.patch.object(
                cli_mod, "launch_browser", return_value=fake_browser
            ), mock.patch.object(cli_mod, "install_login_helpers"), mock.patch.object(
                cli_mod, "wait_for_manual_login", return_value=fake_page
            ), mock.patch.object(
                cli_mod,
                "discover_sidebar_items",
                return_value=[SidebarItem(group="", title="Authorization", index=0)],
            ), mock.patch.object(
                cli_mod, "fetch_all_sections", return_value=[section]
            ):
                rc = cli_mod.main(["--output", str(out_dir), "--country", "KE"])

            self.assertEqual(rc, 0)
            self.assertTrue((out_dir / "authorization.md").exists())
            self.assertTrue((out_dir / "INDEX.md").exists())
            self.assertIn("[Authorization](./authorization.md)", (out_dir / "INDEX.md").read_text(encoding="utf-8"))
            fake_browser.close.assert_called_once()


class TestBootstrap(unittest.TestCase):
    def test_get_venv_python_paths(self) -> None:
        venv_dir = Path("/tmp/example/.venv")
        self.assertEqual(
            bootstrap.get_venv_python(venv_dir, is_windows=False),
            venv_dir / "bin" / "python",
        )
        self.assertEqual(
            bootstrap.get_venv_python(venv_dir, is_windows=True),
            venv_dir / "Scripts" / "python.exe",
        )

    def test_ensure_venv_syncs_requirements_and_browser_stamps(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            script_dir = Path(tmp)
            req_file = script_dir / "requirements.txt"
            req_file.write_text("beautifulsoup4>=4.12.0,<5.0.0\n", encoding="utf-8")

            def _fake_create(venv_dir: Path, with_pip: bool = True) -> None:
                py = bootstrap.get_venv_python(venv_dir)
                py.parent.mkdir(parents=True, exist_ok=True)
                py.write_text("", encoding="utf-8")

            with mock.patch.object(bootstrap.venv, "create", side_effect=_fake_create), mock.patch.object(
                bootstrap.subprocess, "run"
            ) as run_mock:
                bootstrap.ensure_venv(script_dir, install_browser=False)
                self.assertEqual(run_mock.call_count, 1)
                self.assertIn("pip", run_mock.call_args[0][0])

                # Second call with unchanged requirements.txt does nothing.
                bootstrap.ensure_venv(script_dir, install_browser=False)
                self.assertEqual(run_mock.call_count, 1)

                # Requesting browser runs playwright install chromium once.
                bootstrap.ensure_venv(script_dir, install_browser=True)
                self.assertEqual(run_mock.call_count, 2)
                self.assertIn("playwright", run_mock.call_args[0][0])

                # Updating requirements.txt re-syncs pip.
                req_file.write_text("beautifulsoup4>=4.12.1,<5.0.0\n", encoding="utf-8")
                bootstrap.ensure_venv(script_dir, install_browser=False)
                self.assertEqual(run_mock.call_count, 3)

    def test_ensure_venv_cleans_up_on_initial_failure(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            script_dir = Path(tmp)
            (script_dir / "requirements.txt").write_text("playwright>=1.49.0,<2.0.0\n", encoding="utf-8")

            def _fake_create(venv_dir: Path, with_pip: bool = True) -> None:
                py = bootstrap.get_venv_python(venv_dir)
                py.parent.mkdir(parents=True, exist_ok=True)
                py.write_text("", encoding="utf-8")

            with mock.patch.object(bootstrap.venv, "create", side_effect=_fake_create), mock.patch.object(
                bootstrap.subprocess,
                "run",
                side_effect=subprocess.CalledProcessError(1, ["pip"]),
            ):
                with self.assertRaises(subprocess.CalledProcessError):
                    bootstrap.ensure_venv(script_dir, install_browser=False)

            self.assertFalse((script_dir / ".venv").exists())


if __name__ == "__main__":
    unittest.main()
