#!/usr/bin/env python3
"""Small dependency-free Markdown → self-contained HTML renderer.

Supports: headings, paragraphs, bullet lists, fenced code blocks, simple pipe
tables, inline `code`, **bold**, and *italic*. Enough for project reports.
"""

from __future__ import annotations

import argparse
import html
import re
from pathlib import Path


def inline(text: str) -> str:
    text = html.escape(text)
    text = re.sub(r"`([^`]+)`", lambda m: f"<code>{m.group(1)}</code>", text)
    text = re.sub(r"\*\*([^*]+)\*\*", lambda m: f"<strong>{m.group(1)}</strong>", text)
    text = re.sub(r"\*([^*]+)\*", lambda m: f"<em>{m.group(1)}</em>", text)
    return text


def render(markdown: str, title: str = "Report") -> str:
    lines = markdown.splitlines()
    out: list[str] = []
    i = 0
    in_list = False
    in_code = False
    paragraph: list[str] = []
    table: list[list[str]] = []

    def flush_paragraph() -> None:
        nonlocal paragraph
        if paragraph:
            out.append("<p>" + " ".join(inline(x) for x in paragraph) + "</p>")
            paragraph = []

    def flush_list() -> None:
        nonlocal in_list
        if in_list:
            out.append("</ul>")
            in_list = False

    def flush_table() -> None:
        nonlocal table
        if not table:
            return
        header = table[0]
        body = table[1:]
        out.append("<table><thead><tr>" + "".join(f"<th>{inline(c)}</th>" for c in header) + "</tr></thead><tbody>")
        for row in body:
            out.append("<tr>" + "".join(f"<td>{inline(c)}</td>" for c in row) + "</tr>")
        out.append("</tbody></table>")
        table = []

    while i < len(lines):
        line = lines[i]
        if line.startswith("```"):
            flush_paragraph(); flush_list(); flush_table()
            if not in_code:
                out.append("<pre><code>")
                in_code = True
            else:
                out.append("</code></pre>")
                in_code = False
            i += 1
            continue
        if in_code:
            out.append(html.escape(line))
            i += 1
            continue
        if not line.strip():
            flush_paragraph(); flush_list(); flush_table()
            i += 1
            continue
        m = re.match(r"^(#{1,6})\s+(.*)$", line)
        if m:
            flush_paragraph(); flush_list(); flush_table()
            level = len(m.group(1))
            out.append(f"<h{level}>{inline(m.group(2).strip())}</h{level}>")
            i += 1
            continue
        if line.strip().startswith("|"):
            flush_paragraph(); flush_list()
            cells = [c.strip() for c in line.strip().strip("|").split("|")]
            if all(re.fullmatch(r":?-{2,}:?", c) for c in cells):
                i += 1
                continue
            table.append(cells)
            i += 1
            continue
        if line.startswith("- "):
            flush_paragraph(); flush_table()
            if not in_list:
                out.append("<ul>")
                in_list = True
            out.append("<li>" + inline(line[2:].strip()) + "</li>")
            i += 1
            continue
        flush_list(); flush_table()
        paragraph.append(line.strip())
        i += 1
    flush_paragraph(); flush_list(); flush_table()
    if in_code:
        out.append("</code></pre>")

    body = "\n".join(out)
    return f"""<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{html.escape(title)}</title>
<style>
body{{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;max-width:1180px;margin:2rem auto;padding:0 1.25rem;line-height:1.6;color:#1f2328}}
h1,h2,h3{{line-height:1.25;margin-top:1.6em}}
table{{border-collapse:collapse;margin:1rem 0;font-size:.94rem}}
th,td{{border:1px solid #d0d7de;padding:.35rem .6rem;text-align:left;vertical-align:top}}
th{{background:#f6f8fa}}
code{{background:#f6f8fa;padding:.1rem .25rem;border-radius:4px;font-size:.92em}}
pre{{background:#f6f8fa;padding:1rem;overflow:auto;border-radius:6px}}
pre code{{background:none;padding:0}}
li{{margin:.2rem 0}}
hr{{border:0;border-top:1px solid #d0d7de;margin:2rem 0}}
</style></head><body>
{body}
</body></html>
"""


def main() -> int:
    parser = argparse.ArgumentParser(description="Render a simple Markdown report to self-contained HTML")
    parser.add_argument("input")
    parser.add_argument("output", nargs="?")
    parser.add_argument("--title", default="")
    args = parser.parse_args()
    inp = Path(args.input)
    out = Path(args.output) if args.output else inp.with_suffix(".html")
    md = inp.read_text(encoding="utf-8")
    title = args.title or next((l.lstrip("# ").strip() for l in md.splitlines() if l.startswith("#")), inp.stem)
    out.write_text(render(md, title), encoding="utf-8")
    print(f"Wrote {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
