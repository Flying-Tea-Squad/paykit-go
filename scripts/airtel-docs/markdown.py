"""Markdown conversion and index generation for Airtel Developer docs."""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Iterable, Optional

from bs4 import BeautifulSoup, NavigableString, Tag


LANGUAGE_FENCE_MAP = {
    "shell": "bash",
    "curl": "bash",
    "bash": "bash",
    "ruby": "ruby",
    "python": "python",
    "javascript": "javascript",
    "js": "javascript",
    "node": "javascript",
    "nodejs": "javascript",
    "java": "java",
    "php": "php",
    "go": "go",
    "golang": "go",
    "json": "json",
    "xml": "xml",
    "csharp": "csharp",
    "c#": "csharp",
}


@dataclass
class DocSection:
    """Structured representation of a single downloaded documentation page."""

    title: str
    slug: str
    url: str
    body_html: str = ""
    code_examples: dict[str, str] = field(default_factory=dict)
    group: str = ""
    version: str = ""
    api_payload: Optional[dict] = None
    api_url: str = ""


def slugify(text: str) -> str:
    """Convert a section title into a safe, lowercase filename slug."""
    cleaned = re.sub(r"[^a-zA-Z0-9]+", "-", text.strip().lower()).strip("-")
    return cleaned or "section"


def _normalize_whitespace(text: str) -> str:
    return re.sub(r"[ \t]+", " ", text).strip()


def _fence_lang(label: str) -> str:
    key = label.strip().lower()
    return LANGUAGE_FENCE_MAP.get(key, re.sub(r"[^a-z0-9_-]", "", key) or "text")


def _table_to_markdown(table: Tag) -> str:
    rows: list[list[str]] = []
    for tr in table.find_all("tr"):
        cells = [
            _normalize_whitespace(cell.get_text(" ", strip=True)).replace("|", r"\|")
            for cell in tr.find_all(["th", "td"])
        ]
        if any(cells):
            rows.append(cells)

    if not rows:
        return ""

    col_count = max(len(r) for r in rows)
    padded = [r + [""] * (col_count - len(r)) for r in rows]

    lines = [
        "| " + " | ".join(padded[0]) + " |",
        "| " + " | ".join(["---"] * col_count) + " |",
    ]
    for row in padded[1:]:
        lines.append("| " + " | ".join(row) + " |")
    return "\n".join(lines)


def _node_to_markdown(node: Tag | NavigableString, list_depth: int = 0) -> str:
    if isinstance(node, NavigableString):
        text = str(node)
        if not text.strip():
            return " " if text else ""
        return re.sub(r"\s+", " ", text)

    name = (node.name or "").lower()
    if name in ("script", "style", "noscript", "svg", "button"):
        return ""

    if name in ("h1", "h2", "h3", "h4", "h5", "h6"):
        level = int(name[1])
        # Reserve H1 for the page title so section headings nest cleanly.
        md_level = min(level + 1, 6) if level == 1 else level
        heading = _normalize_whitespace(node.get_text(" ", strip=True))
        return f"\n\n{'#' * md_level} {heading}\n\n" if heading else ""

    if name == "p":
        inner = "".join(_node_to_markdown(c, list_depth) for c in node.children).strip()
        return f"\n\n{inner}\n\n" if inner else ""

    if name == "br":
        return "  \n"

    if name in ("strong", "b"):
        inner = _normalize_whitespace(node.get_text(" ", strip=True))
        return f"**{inner}**" if inner else ""

    if name in ("em", "i"):
        inner = _normalize_whitespace(node.get_text(" ", strip=True))
        return f"*{inner}*" if inner else ""

    if name == "code":
        if node.parent and node.parent.name == "pre":
            return node.get_text()
        inner = node.get_text().strip()
        return f"`{inner}`" if inner else ""

    if name == "pre":
        code_text = node.get_text().strip("\n")
        if not code_text.strip():
            return ""
        lang = ""
        code_tag = node.find("code")
        if code_tag and code_tag.get("class"):
            for cls in code_tag.get("class", []):
                if cls.startswith("language-"):
                    lang = _fence_lang(cls.removeprefix("language-"))
                    break
        return f"\n\n```{lang}\n{code_text}\n```\n\n"

    if name == "a":
        label = _normalize_whitespace(node.get_text(" ", strip=True))
        href = (node.get("href") or "").strip()
        if not label:
            return ""
        if href and not href.startswith("javascript:"):
            return f"[{label}]({href})"
        return label

    if name in ("ul", "ol"):
        items: list[str] = []
        for idx, li in enumerate(node.find_all("li", recursive=False), start=1):
            prefix = f"{idx}. " if name == "ol" else "- "
            indent = "  " * list_depth
            content = "".join(
                _node_to_markdown(c, list_depth + 1) for c in li.children
            ).strip()
            content = re.sub(r"\n{2,}", "\n" + indent + "  ", content)
            if content:
                items.append(f"{indent}{prefix}{content}")
        return ("\n\n" + "\n".join(items) + "\n\n") if items else ""

    if name == "table":
        md_table = _table_to_markdown(node)
        return f"\n\n{md_table}\n\n" if md_table else ""

    if name == "blockquote":
        inner = "".join(_node_to_markdown(c, list_depth) for c in node.children).strip()
        if not inner:
            return ""
        quoted = "\n".join(f"> {line}" for line in inner.splitlines())
        return f"\n\n{quoted}\n\n"

    if name == "hr":
        return "\n\n---\n\n"

    return "".join(_node_to_markdown(c, list_depth) for c in node.children)


def html_to_markdown(html: str) -> str:
    """Convert a documentation HTML fragment into clean, readable Markdown."""
    if not html or not html.strip():
        return ""
    soup = BeautifulSoup(html, "html.parser")
    raw = "".join(_node_to_markdown(child) for child in soup.children)
    cleaned_lines = [line.rstrip() for line in raw.splitlines()]
    cleaned = re.sub(r"\n{3,}", "\n\n", "\n".join(cleaned_lines)).strip()
    return cleaned


def _clean_code_snippet(code: str) -> str:
    """Strip portal UI chrome (e.g. 'Code samples', 'content_copy') from snippets."""
    lines = code.splitlines()
    filtered = [
        line
        for line in lines
        if line.strip().lower() not in ("code samples", "content_copy")
    ]
    return "\n".join(filtered).strip()


def _md_escape_cell(value: object) -> str:
    if value is None:
        return ""
    text = str(value).strip()
    if "<" in text and ">" in text:
        text = html_to_markdown(text)
    return re.sub(r"\s+", " ", text).replace("|", r"\|")


def _format_json_block(raw: object) -> str:
    if raw is None:
        return ""
    text = str(raw).strip()
    if not text:
        return ""
    return f"```json\n{text}\n```"


def _render_fields_table(
    rows: list[dict],
    columns: list[tuple[str, str]],
) -> str:
    if not rows:
        return ""
    header = "| " + " | ".join(label for label, _ in columns) + " |"
    sep = "| " + " | ".join("---" for _ in columns) + " |"
    body_lines = [
        "| " + " | ".join(_md_escape_cell(row.get(key, "")) for _, key in columns) + " |"
        for row in rows
        if isinstance(row, dict)
    ]
    if not body_lines:
        return ""
    return "\n".join([header, sep, *body_lines])


def _render_collapsible_code_blocks(lang_map: dict, heading: str = "### Code Examples") -> list[str]:
    """Render all language code examples inside collapsible GFM <details> blocks."""
    blocks: list[str] = []
    for lang_label, code in lang_map.items():
        snippet = _clean_code_snippet(str(code or ""))
        if not snippet:
            continue
        title = lang_label.title() if lang_label.islower() else lang_label
        blocks.extend(
            [
                "<details>",
                f"<summary>{title}</summary>",
                "",
                f"```{_fence_lang(lang_label)}",
                snippet,
                "```",
                "",
                "</details>",
                "",
            ]
        )
    if not blocks:
        return []
    return [heading, "", *blocks]


def _row_signature(row: dict, keys: tuple[str, ...]) -> tuple[str, ...]:
    """Build a normalized identity signature for strict-intersection deduplication."""
    return tuple(
        re.sub(r"\s+", " ", _md_escape_cell(row.get(k, "")).lower()).strip()
        for k in keys
    )


def _compute_common_rows(
    apis: list[dict],
    field_key: str,
    sig_keys: tuple[str, ...],
) -> tuple[list[dict], set[tuple[str, ...]]]:
    """Return rows that appear with the exact same signature in EVERY endpoint."""
    if len(apis) < 2:
        return [], set()

    sig_sets: list[set[tuple[str, ...]]] = []
    first_rows: list[dict] = []
    for idx, api in enumerate(apis):
        rows = api.get(field_key)
        if not isinstance(rows, list) or not rows:
            return [], set()
        sigs = {
            _row_signature(r, sig_keys)
            for r in rows
            if isinstance(r, dict) and r.get("name")
        }
        if not sigs:
            return [], set()
        sig_sets.append(sigs)
        if idx == 0:
            first_rows = [r for r in rows if isinstance(r, dict) and r.get("name")]

    common_sigs = set.intersection(*sig_sets)
    if not common_sigs:
        return [], set()

    seen: set[tuple[str, ...]] = set()
    common_rows: list[dict] = []
    for row in first_rows:
        sig = _row_signature(row, sig_keys)
        if sig in common_sigs and sig not in seen:
            seen.add(sig)
            common_rows.append(row)
    return common_rows, common_sigs


def _filter_rows(
    rows: list[dict],
    common_sigs: set[tuple[str, ...]],
    sig_keys: tuple[str, ...],
) -> list[dict]:
    if not common_sigs:
        return rows
    return [
        r
        for r in rows
        if isinstance(r, dict) and _row_signature(r, sig_keys) not in common_sigs
    ]


def _github_anchor(heading: str) -> str:
    """Convert a Markdown heading to a GitHub-style anchor slug."""
    cleaned = re.sub(r"[^\w\s-]", "", heading.strip().lower())
    return re.sub(r"\s+", "-", cleaned)


def _insert_table_of_contents(body_lines: list[str]) -> list[str]:
    """Prepend a dynamic Table of Contents for pages with 2+ H2 sections."""
    headings: list[str] = []
    in_code = False
    for line in body_lines:
        if line.strip().startswith("```"):
            in_code = not in_code
            continue
        if not in_code and line.startswith("## "):
            headings.append(line.removeprefix("## ").strip())

    if len(headings) < 2:
        return body_lines

    toc: list[str] = ["## Contents", ""]
    seen_anchors: dict[str, int] = {}
    for h in headings:
        base = _github_anchor(h)
        count = seen_anchors.get(base, 0)
        seen_anchors[base] = count + 1
        anchor = f"{base}-{count}" if count > 0 else base
        toc.append(f"- [{h}](#{anchor})")
    toc.append("")
    return [*toc, *body_lines]


def _render_html_blocks(blocks: list) -> list[str]:
    out: list[str] = []
    for block in blocks:
        if isinstance(block, str):
            md = html_to_markdown(block)
            if md:
                out.extend([md, ""])
        elif isinstance(block, dict):
            heading = str(block.get("title") or block.get("name") or "").strip()
            if heading:
                out.extend([f"## {heading}", ""])
            for key in ("description", "content", "html", "body"):
                val = block.get(key)
                if isinstance(val, str) and val.strip():
                    md = html_to_markdown(val)
                    if md:
                        out.extend([md, ""])
            lang_map = block.get("language_request_json") or block.get("code_examples")
            if isinstance(lang_map, dict) and lang_map:
                out.extend(_render_collapsible_code_blocks(lang_map))
    return out


def _render_custom_tables(tables: list) -> list[str]:
    """Render Airtel's ``table[]`` schema/table_data entries as Markdown tables."""
    out: list[str] = []
    for tbl in tables:
        if not isinstance(tbl, dict):
            continue
        name = str(tbl.get("name") or "").strip()
        if name:
            out.extend([f"## {name}", ""])
        for note_key in ("description", "header_note"):
            val = tbl.get(note_key)
            if isinstance(val, str) and val.strip():
                md = html_to_markdown(val)
                if md:
                    out.extend([md, ""])

        schema = tbl.get("schema") or []
        columns: list[tuple[str, str]] = [
            (str(col.get("label") or col.get("key") or ""), str(col.get("key") or ""))
            for col in schema
            if isinstance(col, dict)
            and col.get("key")
            and str(col.get("type") or "").lower() != "isedit"
            and str(col.get("key") or "").lower() != "isedit"
        ]
        rows = tbl.get("table_data") or []
        if columns and isinstance(rows, list) and rows:
            md_table = _render_fields_table(rows, columns)
            if md_table:
                out.extend([md_table, ""])

        footer = tbl.get("footer_note")
        if isinstance(footer, str) and footer.strip():
            md = html_to_markdown(footer)
            if md:
                out.extend([f"> {md}", ""])
    return out


def _render_api_payload_body(payload: dict) -> list[str]:
    """Render the inner ``data.data`` object from Airtel's product-documentation API."""
    # Unwrap {status_code, data: {data: {...}}} if full envelope was passed.
    inner = payload
    if isinstance(inner.get("data"), dict):
        inner = inner["data"]
        if isinstance(inner.get("data"), dict):
            inner = inner["data"]

    lines: list[str] = []

    staging_url = str(inner.get("url") or inner.get("staging_url") or "").strip()
    prod_url = str(inner.get("production_url") or "").strip()
    if staging_url or prod_url:
        lines.append("## Base URLs")
        lines.append("")
        if staging_url:
            lines.append(f"- **Staging**: `{staging_url}`")
        if prod_url:
            lines.append(f"- **Production**: `{prod_url}`")
        lines.append("")

    for key in ("description", "version_highlights"):
        val = inner.get(key)
        if isinstance(val, str) and val.strip():
            md = html_to_markdown(val)
            if md:
                lines.extend([md, ""])

    html_blocks = inner.get("html")
    if isinstance(html_blocks, list) and html_blocks:
        lines.extend(_render_html_blocks(html_blocks))

    custom_tables = inner.get("table")
    if isinstance(custom_tables, list) and custom_tables:
        lines.extend(_render_custom_tables(custom_tables))

    raw_apis = inner.get("apis")
    visible_apis = [
        api
        for api in (raw_apis if isinstance(raw_apis, list) else [])
        if isinstance(api, dict) and not api.get("is_hidden")
    ]

    param_sig_keys = ("name", "in", "type", "required", "description")
    req_sig_keys = ("name", "type", "required", "description")
    resp_sig_keys = ("name", "type", "description")

    param_cols = [
        ("Name", "name"),
        ("In", "in"),
        ("Type", "type"),
        ("Required", "required"),
        ("Example", "x-example"),
        ("Description", "description"),
    ]
    req_cols = [
        ("Attribute", "name"),
        ("Type", "type"),
        ("Required", "required"),
        ("Example", "example"),
        ("Description", "description"),
    ]
    resp_cols = [
        ("Attribute", "name"),
        ("Type", "type"),
        ("Example", "example"),
        ("Description", "description"),
    ]

    common_params, common_param_sigs = _compute_common_rows(
        visible_apis, "parameters", param_sig_keys
    )
    common_req, common_req_sigs = _compute_common_rows(
        visible_apis, "request_body", req_sig_keys
    )
    common_resp, common_resp_sigs = _compute_common_rows(
        visible_apis, "response_body", resp_sig_keys
    )

    if common_params:
        table = _render_fields_table(common_params, param_cols)
        if table:
            lines.extend(["## Common Parameters", "", table, ""])
    if common_req:
        table = _render_fields_table(common_req, req_cols)
        if table:
            lines.extend(["## Common Request Fields", "", table, ""])
    if common_resp:
        table = _render_fields_table(common_resp, resp_cols)
        if table:
            lines.extend(["## Common Response Fields", "", table, ""])

    for api in visible_apis:
        api_name = str(api.get("name") or "Endpoint").strip()
        method = str(api.get("method") or "").strip().upper()
        path = str(api.get("path") or api.get("url") or "").strip()

        lines.append(f"## {api_name}")
        lines.append("")
        if method or path:
            lines.append(f"`{method} {path}`".strip())
            lines.append("")

        for note_key in ("description", "header_note"):
            note_val = api.get(note_key)
            if isinstance(note_val, str) and note_val.strip():
                md = html_to_markdown(note_val)
                if md:
                    lines.extend([md, ""])

        params = api.get("parameters")
        if isinstance(params, list) and params:
            unique_params = _filter_rows(params, common_param_sigs, param_sig_keys)
            if unique_params:
                table = _render_fields_table(unique_params, param_cols)
                if table:
                    lines.extend(["### Parameters", ""])
                    if common_param_sigs:
                        lines.extend(
                            ["*(In addition to [Common Parameters](#common-parameters))*", ""]
                        )
                    lines.extend([table, ""])
            elif common_param_sigs:
                lines.extend(
                    ["### Parameters", "", "*(Uses [Common Parameters](#common-parameters))*", ""]
                )

        req_body = api.get("request_body")
        req_obj = api.get("request_obj")
        if (isinstance(req_body, list) and req_body) or (
            isinstance(req_obj, str) and req_obj.strip()
        ):
            lines.extend(["### Request Body", ""])
            if isinstance(req_body, list) and req_body:
                unique_req = _filter_rows(req_body, common_req_sigs, req_sig_keys)
                if unique_req:
                    if common_req_sigs:
                        lines.extend(
                            [
                                "*(In addition to [Common Request Fields](#common-request-fields))*",
                                "",
                            ]
                        )
                    table = _render_fields_table(unique_req, req_cols)
                    if table:
                        lines.extend([table, ""])
                elif common_req_sigs:
                    lines.extend(
                        ["*(Uses [Common Request Fields](#common-request-fields))*", ""]
                    )
            req_block = _format_json_block(req_obj)
            if req_block:
                lines.extend(["#### Request Example", "", req_block, ""])

        resp_body = api.get("response_body")
        resp_obj = api.get("response_obj")
        resp_list = api.get("response_list")
        if (
            (isinstance(resp_body, list) and resp_body)
            or (isinstance(resp_obj, str) and resp_obj.strip())
            or (isinstance(resp_list, list) and resp_list)
        ):
            lines.extend(["### Response Body", ""])
            if isinstance(resp_body, list) and resp_body:
                unique_resp = _filter_rows(resp_body, common_resp_sigs, resp_sig_keys)
                if unique_resp:
                    if common_resp_sigs:
                        lines.extend(
                            [
                                "*(In addition to [Common Response Fields](#common-response-fields))*",
                                "",
                            ]
                        )
                    table = _render_fields_table(unique_resp, resp_cols)
                    if table:
                        lines.extend([table, ""])
                elif common_resp_sigs:
                    lines.extend(
                        ["*(Uses [Common Response Fields](#common-response-fields))*", ""]
                    )
            resp_block = _format_json_block(resp_obj)
            if resp_block:
                lines.extend(["#### Response Example", "", resp_block, ""])
            if isinstance(resp_list, list):
                for idx, item in enumerate(resp_list, start=1):
                    if not isinstance(item, dict):
                        continue
                    obj_block = _format_json_block(item.get("obj"))
                    if obj_block:
                        heading = (
                            str(item.get("name") or item.get("title") or "").strip()
                            or f"Additional Response Example {idx}"
                        )
                        lines.extend([f"#### {heading}", "", obj_block, ""])

        lang_map = api.get("language_request_json")
        if isinstance(lang_map, dict) and lang_map:
            lines.extend(_render_collapsible_code_blocks(lang_map))

        footer_note = api.get("footer_note")
        if isinstance(footer_note, str) and footer_note.strip():
            md = html_to_markdown(footer_note)
            if md:
                lines.extend([f"> {md}", ""])

    error_codes = inner.get("errorCodes")
    if isinstance(error_codes, list) and error_codes:
        lines.extend(["## Error Codes", ""])
        ec_desc = inner.get("errorCodesDescription")
        if isinstance(ec_desc, str) and ec_desc.strip():
            md = html_to_markdown(ec_desc)
            if md:
                lines.extend([md, ""])
        table = _render_fields_table(
            error_codes,
            [
                ("Code", "code"),
                ("Reason", "reason"),
                ("Description", "description"),
            ],
        )
        if table:
            lines.extend([table, ""])

    return lines


def render_section_markdown(
    section: DocSection,
    fetched_at: Optional[datetime] = None,
) -> str:
    """Render a DocSection (API payload or HTML + examples) as Markdown."""
    ts = (fetched_at or datetime.now(timezone.utc)).strftime("%Y-%m-%d %H:%M UTC")
    lines: list[str] = [f"# {section.title}", ""]

    meta_parts: list[str] = [f"**Source**: {section.url}"]
    if section.api_url:
        meta_parts.append(f"**API**: {section.api_url}")
    if section.group and section.group != section.title:
        meta_parts.append(f"**Group**: {section.group}")
    if section.version:
        meta_parts.append(f"**Version**: {section.version}")
    meta_parts.append(f"**Fetched**: {ts}")

    lines.append(" | ".join(meta_parts))
    lines.append("")
    lines.append("---")
    lines.append("")

    if section.api_payload:
        api_lines = _render_api_payload_body(section.api_payload)
        if api_lines:
            lines.extend(_insert_table_of_contents(api_lines))
            return "\n".join(lines).rstrip() + "\n"

    body_lines: list[str] = []
    body_md = html_to_markdown(section.body_html)
    if body_md:
        body_lines.extend([body_md, ""])

    if section.code_examples:
        body_lines.extend(
            _render_collapsible_code_blocks(
                section.code_examples, heading="## Code Examples"
            )
        )

    lines.extend(_insert_table_of_contents(body_lines))
    return "\n".join(lines).rstrip() + "\n"


def render_index_markdown(
    sections: Iterable[tuple[DocSection, str]],
    portal_url: str,
    country: str = "",
    fetched_at: Optional[datetime] = None,
) -> str:
    """Render an INDEX.md overview linking to all downloaded Markdown files."""
    ts = (fetched_at or datetime.now(timezone.utc)).strftime("%Y-%m-%d %H:%M UTC")
    lines = [
        "# Airtel Developer Documentation (Offline Index)",
        "",
        f"- **Portal**: {portal_url}",
    ]
    if country:
        lines.append(f"- **Country**: {country}")
    lines.append(f"- **Fetched**: {ts}")
    lines.append("")
    lines.append("## Sections")
    lines.append("")

    for section, filename in sections:
        label = (
            f"{section.group} — {section.title}"
            if section.group and section.group != section.title
            else section.title
        )
        langs = ", ".join(section.code_examples.keys())
        suffix = f" *(examples: {langs})*" if langs else ""
        lines.append(f"- [{label}](./{filename}){suffix}")

    return "\n".join(lines).rstrip() + "\n"


def write_section_file(output_dir: Path, section: DocSection) -> str:
    """Write a DocSection to ``<slug>.md`` inside ``output_dir`` and return its filename."""
    output_dir.mkdir(parents=True, exist_ok=True)
    filename = f"{section.slug}.md"
    (output_dir / filename).write_text(render_section_markdown(section), encoding="utf-8")
    return filename


def _read_title_from_markdown(path: Path) -> str:
    """Extract the first H1 heading from a Markdown file, falling back to its stem."""
    try:
        for line in path.read_text(encoding="utf-8").splitlines():
            stripped = line.strip()
            if stripped.startswith("# "):
                return stripped.removeprefix("# ").strip()
    except Exception:
        pass
    return path.stem


def write_index_from_directory(
    output_dir: Path,
    portal_url: str,
    country: str = "",
    fetched_at: Optional[datetime] = None,
) -> Path:
    """Scan all ``*.md`` files in ``output_dir`` (except INDEX.md) and write INDEX.md."""
    ts = (fetched_at or datetime.now(timezone.utc)).strftime("%Y-%m-%d %H:%M UTC")
    lines = [
        "# Airtel Developer Documentation (Offline Index)",
        "",
        f"- **Portal**: {portal_url}",
    ]
    if country:
        lines.append(f"- **Country**: {country}")
    lines.append(f"- **Updated**: {ts}")
    lines.append("")
    lines.append("## Sections")
    lines.append("")

    md_files = sorted(
        p for p in output_dir.glob("*.md") if p.name.upper() != "INDEX.MD"
    )
    for md_path in md_files:
        title = _read_title_from_markdown(md_path)
        lines.append(f"- [{title}](./{md_path.name})")

    index_path = output_dir / "INDEX.md"
    index_path.write_text("\n".join(lines).rstrip() + "\n", encoding="utf-8")
    return index_path
