"""Unit tests for the Airtel Developer Portal offline docs downloader."""

from __future__ import annotations

import sys
import tempfile
import unittest
from datetime import datetime, timezone
from pathlib import Path

# Allow running via `python3 -m unittest discover -s scripts/airtel-docs`.
SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

from browser import BrowserSpec, map_os_browser_to_spec, resolve_browser_spec
from markdown import (
    DocSection,
    html_to_markdown,
    render_index_markdown,
    render_section_markdown,
    slugify,
    write_index_from_directory,
    write_section_file,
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
            (out / "authorization.md").write_text("# Authorization\n", encoding="utf-8")
            (out / "kyc.md").write_text("# KYC\n", encoding="utf-8")
            index_path = write_index_from_directory(
                out, portal_url="https://developers.airtelkenya.com/", country="KE"
            )
            content = index_path.read_text(encoding="utf-8")
            self.assertIn("[Authorization](./authorization.md)", content)
            self.assertIn("[KYC](./kyc.md)", content)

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


if __name__ == "__main__":
    unittest.main()
