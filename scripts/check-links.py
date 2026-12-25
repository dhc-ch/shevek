#!/usr/bin/env python3
"""Check the Markdown files' relative links and anchors, offline, and that docs/README.md reaches every docs page."""

import re
import subprocess
import sys
from pathlib import Path

LINK = re.compile(r"\]\(<?([^)\s>]*)>?(?:\s+\"[^\"]*\")?\)")
INDEX = Path("docs/README.md")


def prose(text: str) -> list[str]:
    lines, fence = [], None
    for line in text.splitlines():
        mark = re.match(r"\s*(`{3,}|~{3,})", line)
        if fence is None and mark:
            fence = mark[1]
        elif fence is not None:
            if mark and mark[1].startswith(fence):
                fence = None
        else:
            lines.append(line)
    return lines


def anchors(lines: list[str]) -> set[str]:
    found: set[str] = set()
    for line in lines:
        heading = re.match(r"#{1,6}\s+(.*?)\s*#*$", line)
        if not heading:
            continue
        title = re.sub(r"\[([^]]*)\]\([^)]*\)", r"\1", heading[1])
        slug = re.sub(r"[^\w\- ]", "", title.lower()).replace(" ", "-")
        name, n = slug, 0
        while name in found:
            n += 1
            name = f"{slug}-{n}"
        found.add(name)
    return found


def main() -> int:
    listed = subprocess.run(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "*.md"],
        check=True, capture_output=True, text=True,
    ).stdout.splitlines()
    pages = {p: prose(p.read_text()) for p in map(Path, listed) if p.is_file()}
    names = {p: anchors(lines) for p, lines in pages.items()}
    root = Path.cwd()
    errors, links = [], {p: set() for p in pages}
    for page, lines in pages.items():
        for target in LINK.findall(re.sub(r"`[^`\n]*`", "", "\n".join(lines))):
            if re.match(r"[a-z][a-z0-9+.-]*:", target):
                continue
            path, _, anchor = target.partition("#")
            full = (page.parent / path).resolve() if path else (root / page)
            if not full.exists() or not full.is_relative_to(root):
                errors.append(f"{page}: {target}: no such file")
                continue
            to = full.relative_to(root)
            if to in pages:
                links[page].add(to)
                if anchor and anchor not in names[to]:
                    errors.append(f"{page}: {target}: no such heading")
    reached, todo = {INDEX}, [INDEX]
    while todo:
        for to in links.get(todo.pop(), ()):
            if to not in reached:
                reached.add(to)
                todo.append(to)
    errors += [f"{p}: not reachable from {INDEX}" for p in pages if p.parts[0] == "docs" and p not in reached]
    print("\n".join(sorted(errors)) or f"{len(pages)} files, every link resolves")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
