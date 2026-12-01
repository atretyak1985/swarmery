#!/usr/bin/env python3
"""Draw the article's two charts as SVG from numbers.md (sections 2 and 4).

    python3 charts.py ../assets

Substack takes PNG, so each SVG is then rendered with headless Chrome:

    chrome --headless --screenshot=<name>.png --window-size=800,<height> \
           --force-device-scale-factor=2 --hide-scrollbars <name>.svg

The script prints each file with the height to pass.
"""

from __future__ import annotations

import sys
from pathlib import Path

WIDTH = 800
SURFACE, INK, SECONDARY, MUTED = "#fcfcfb", "#0b0b0b", "#52514e", "#898781"
FONT = 'system-ui, -apple-system, "Segoe UI", sans-serif'

# numbers.md section 2: active lessons by verdict, measured 2026-12-01.
VERDICTS = [
    ("confounded", 38, "#eb6834"),
    ("insufficient data", 24, "#c3c2b7"),
    ("helped", 2, "#2a78d6"),
    ("hurt", 1, "#104281"),
    ("no effect", 1, "#86b6ef"),
]
# numbers.md section 4: lesson candidates per generation run.
BEFORE = (29, 33)  # runs, candidates
AFTER = (102, 42)
NO_ENTRY_SHARE = "39%"


def text(x: float, y: float, body: str, size: int = 13, fill: str = INK, weight: int = 400, anchor: str = "start") -> str:
    return f'<text x="{x:.1f}" y="{y:.1f}" font-size="{size}" font-weight="{weight}" fill="{fill}" text-anchor="{anchor}">{body}</text>'


def svg(height: int, title: str, subtitle: str, desc: str, body: list[str]) -> str:
    return "\n".join(
        [
            f'<svg xmlns="http://www.w3.org/2000/svg" width="{WIDTH}" height="{height}" viewBox="0 0 {WIDTH} {height}" font-family=\'{FONT}\' role="img">',
            f"<title>{title}</title><desc>{desc}</desc>",
            f'<rect width="{WIDTH}" height="{height}" fill="{SURFACE}"/>',
            text(32, 44, title, size=20, weight=600),
            text(32, 68, subtitle, fill=SECONDARY),
            *body,
            "</svg>",
        ]
    )


def verdicts() -> tuple[int, str]:
    total = sum(n for _, n, _ in VERDICTS)
    x0, span, y = 32.0, WIDTH - 64.0, 100.0
    body, x = [], x0
    for _, n, fill in VERDICTS:
        w = span * n / total
        body.append(f'<rect x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="40" fill="{fill}"/>')
        x += w
    ly = y + 76
    for i, (label, n, fill) in enumerate(VERDICTS):
        lx = x0 + (i % 3) * 245
        row = ly + (i // 3) * 26
        body += [
            f'<rect x="{lx:.1f}" y="{row - 11:.1f}" width="12" height="12" rx="2" fill="{fill}"/>',
            text(lx + 18, row, f"{label}: {n}", fill=SECONDARY),
        ]
    height = 250
    return height, svg(
        height,
        f"{total} active lessons, by verdict",
        "Measured 1 Dec 2026, four weeks after the verdicts went live",
        "38 confounded, 24 insufficient data, 2 helped, 1 hurt, 1 no effect.",
        body,
    )


def per_run() -> tuple[int, str]:
    rows = [
        ("2 weeks before", BEFORE, MUTED),
        ("after the change", AFTER, "#2a78d6"),
    ]
    rates = [c / r for _, (r, c), _ in rows]
    top = max(rates)
    x0, span = 180.0, WIDTH - 180.0 - 190.0
    body = []
    for i, ((label, (runs, cands), fill), rate) in enumerate(zip(rows, rates)):
        y = 100 + i * 56
        w = span * rate / top
        body += [
            text(32, y + 24, label, fill=SECONDARY),
            f'<rect x="{x0:.1f}" y="{y:.1f}" width="{w:.1f}" height="34" rx="3" fill="{fill}"/>',
            text(x0 + w + 10, y + 23, f"{rate:.2f}", size=16, weight=600),
            text(x0 + w + 54, y + 23, f"({cands} / {runs} runs)", fill=MUTED),
        ]
    body.append(text(32, 240, f'After the change, "no lesson" was the answer in {NO_ENTRY_SHARE} of runs.', fill=SECONDARY))
    height = 270
    return height, svg(
        height,
        "Lesson candidates per run",
        "At most one lesson per run, with a confidence, or a reason for none",
        f"1.14 candidates per run before the change, 0.41 after; no lesson in {NO_ENTRY_SHARE} of runs after.",
        body,
    )


def main() -> None:
    out = Path(sys.argv[1] if len(sys.argv) > 1 else "../assets")
    out.mkdir(parents=True, exist_ok=True)
    for name, (height, body) in (("verdicts", verdicts()), ("lessons-per-run", per_run())):
        (out / f"{name}.svg").write_text(body + "\n")
        print(f"{name}.svg {height}")


if __name__ == "__main__":
    main()
