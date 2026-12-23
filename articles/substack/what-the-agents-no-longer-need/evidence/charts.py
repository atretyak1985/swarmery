#!/usr/bin/env python3
"""Draw the article's charts as SVG from numbers.md, one set per language.

    python3 charts.py ../assets          # English
    python3 charts.py ../assets/uk uk    # Ukrainian

Substack takes PNG, so each SVG is then rendered with headless Chrome at a
device scale factor of 2. The script prints each file with its height.
"""

from __future__ import annotations

import sys
from pathlib import Path

W = 800
SURFACE, INK, SECONDARY, MUTED = "#fcfcfb", "#0b0b0b", "#52514e", "#898781"
BLUE, ORANGE, GREY, DEEP = "#2a78d6", "#eb6834", "#c3c2b7", "#104281"
FONT = "system-ui, -apple-system, 'Segoe UI', sans-serif"
UK = len(sys.argv) > 2 and sys.argv[2] == "uk"


def tr(en: str, uk: str) -> str:
    return uk if UK else en


def num(n: int) -> str:
    return f"{n:,}".replace(",", "\u00a0" if UK else ",")


def usd(x: float) -> str:
    return "$" + (f"{x:.2f}".replace(".", ",") if UK else f"{x:.2f}")


def text(x, y, body, size=14, fill=INK, weight=400, anchor="start"):
    return (
        f'<text x="{x:.1f}" y="{y:.1f}" font-size="{size}" font-weight="{weight}" '
        f'fill="{fill}" text-anchor="{anchor}">{body}</text>'
    )


def rect(x, y, w, h, fill, rx=3):
    return f'<rect x="{x:.1f}" y="{y:.1f}" width="{w:.1f}" height="{h}" rx="{rx}" fill="{fill}"/>'


def svg(height, title, subtitle, body):
    head = (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{W}" height="{height}" '
        f'viewBox="0 0 {W} {height}" font-family="{FONT}" role="img">'
    )
    return "\n".join(
        [head, f"<title>{title}</title>", rect(0, 0, W, height, SURFACE, 0),
         text(32, 44, title, 21, weight=600), text(32, 70, subtitle, fill=SECONDARY), *body, "</svg>"]
    )


def nobody_asked():
    rows = [
        (tr("Classifier", "Класифікатор"), num(18353), tr("answers", "відповіді"), tr("0 changed a decision", "0 змінили рішення")),
        (tr("Nightly triage", "Нічний тріаж"), num(3361), tr("verdicts", "вердикт"),
         tr(f"{num(3360)} of them graded the classifier", f"{num(3360)} з них оцінювали класифікатор")),
        ("Improve", "0", tr("trial runs", "пробних запусків"), tr("nothing new since 7 October", "нічого нового з 7 жовтня")),
    ]
    body = []
    for i, (name, n, unit, result) in enumerate(rows):
        y = 124 + i * 62
        body += [
            f'<line x1="32" x2="{W - 32}" y1="{y - 34}" y2="{y - 34}" stroke="#e4e3dc"/>',
            text(32, y, name, 16, weight=600),
            text(300, y, n, 24, BLUE, 600, "end"),
            text(310, y, unit, fill=SECONDARY),
            text(450, y, result, 15),
        ]
    return svg(280, tr("Three parts nothing depended on", "Три частини, від яких нічого не залежало"),
               tr("60 days, 24 October to 23 December 2026", "60 днів, 24 жовтня – 23 грудня 2026"), body)


def two_bars(title, subtitle, rows, fmt, target=None):
    top = max(v for _, v, _ in rows)
    x0, span, body = 170.0, W - 170.0 - 130.0, []
    for i, (label, v, fill) in enumerate(rows):
        y, w = 104 + i * 58, span * v / top
        body += [text(32, y + 24, label, 15, SECONDARY), rect(x0, y, w, 36, fill),
                 text(x0 + w - 12, y + 25, fmt(v), 18, INK if fill == GREY else "#fff", 600, "end")]
    height = 236
    if target:
        x = x0 + span * target / top
        body += [f'<line x1="{x:.1f}" x2="{x:.1f}" y1="96" y2="212" stroke="{INK}" stroke-dasharray="4 4"/>',
                 text(x, 230, tr(f"target {num(target)}", f"ціль {num(target)}"), 13, SECONDARY, anchor="middle")]
        height = 250
    return svg(height, title, subtitle, body)


def start_context():
    return two_bars(
        tr("First request of a real phase, tokens", "Перший запит справжньої фази, токени"),
        tr("Measured on 23 December 2026, before and after the last change", "Виміряно 23 грудня 2026, до і після останньої зміни"),
        [(tr("before", "до"), 62348, GREY), (tr("after", "після"), 47375, BLUE)], num, 50000)


def effort():
    return two_bars(
        tr("Cost of a phase run that did work, Opus 5.5", "Вартість запуску, який щось зробив, Opus 5.5"),
        tr("Two months of runs, API list price. Not the same phases, so not a proof.",
           "Запуски за два місяці, ціни API. Фази різні, тож це не доказ."),
        [("high", 4.76, GREY), ("medium", 1.97, BLUE)], usd)


def two_reviewers():
    parts = [
        (tr("only the reviewer failed it", "проблему знайшов лише рецензент"), 39, BLUE, "#fff"),
        (tr("only the verifier failed it", "лише верифікатор"), 20, ORANGE, "#fff"),
        (tr("both failed it", "обидва"), 16, DEEP, "#fff"),
        (tr("passed both", "пройшли в обох"), 204, GREY, INK),
    ]
    total, x, body = sum(p[1] for p in parts), 32.0, []
    for i, (label, n, fill, ink) in enumerate(parts):
        w = (W - 64) * n / total
        body += [rect(x, 100, w - 2, 48, fill, 2), text(x + (w - 2) / 2, 130, str(n), 16, ink, 600, "middle")]
        x += w
        lx, ly = 32 + (i % 2) * 370, 186 + (i // 2) * 28
        body += [rect(lx, ly - 12, 13, 13, fill, 2), text(lx + 21, ly, f"{label}: {n}", 15, SECONDARY)]
    return svg(240, tr("Two checkers find different problems", "Двоє перевіряльників знаходять різне"),
               tr("279 phases that went through both, 60 days", "279 фаз, які пройшли через обох, 60 днів"), body)


def main() -> None:
    out = Path(sys.argv[1] if len(sys.argv) > 1 else "../assets")
    out.mkdir(parents=True, exist_ok=True)
    for name, body in (("nobody-asked", nobody_asked()), ("start-context", start_context()),
                       ("effort", effort()), ("two-reviewers", two_reviewers())):
        (out / f"{name}.svg").write_text(body + "\n")
        print(name, body.split('height="', 1)[1].split('"', 1)[0])


if __name__ == "__main__":
    main()
