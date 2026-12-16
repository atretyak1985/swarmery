# Critique rubric

Eight dimensions, each scored 0–4, total out of 32. Every score cites evidence: a `file:line`,
a region of a named screenshot (`390x844.png, hero`), or a `census.json` number. A score
without evidence is not reported.

| Score | Meaning |
|---|---|
| 0 | broken — fails the reader (floor violation lives here) |
| 1 | generic — the default, unchosen |
| 2 | competent — correct, interchangeable |
| 3 | deliberate — clearly chosen, consistent |
| 4 | distinctive — chosen, consistent and memorable; you would point at it |

## The eight dimensions

1. **Distinctiveness.** Run the brand-blind test: hide the logo and the name; name three
   competitors this page could belong to. If you can, the score is ≤ 2. Count unexplained
   reflexes from `slop-catalog.md`. Is there a signature move?
2. **Hierarchy.** Is there one obvious first thing per screen, then a second? Does the eye path
   match the visitor's job? Squint at the 1440 shot.
3. **Typography.** Families and sizes in the census (fewer, intentional is better), a scale with
   a ratio, line length, leading, heading levels in order, real typographic detail.
4. **Colour.** Palette from a source or from defaults? One signal colour or five? Contrast of
   the rendered pairs (floor F-5). Does colour carry meaning (state, emphasis) or only decoration?
5. **Layout & rhythm.** One spacing scale, consistent section rhythm, grid discipline or
   deliberate breaks, behaviour at 768 and 390.
6. **Content & copy.** Does the copy say what this product is, concretely? Stock verbs (R-13),
   invented proof (F-4), page order by template (R-12) vs by the visitor's questions.
7. **Interaction & motion.** States designed (hover, focus, empty, error, loading), motion with a
   purpose, reduced-motion path, focus visible.
8. **Craft & accessibility.** Overflow, alignment, image treatment, semantic markup, alt text,
   keyboard path. Floor findings here drop the score to 0 regardless of looks.

## Report shape

```markdown
# Design review — <page>, <date>

**Verdict.** <two sentences: what works, what makes it generic or broken>

**Brand-blind:** could pass for <A>, <B>, <C> — <why>.  (or: "would not pass for anything else — <signature move>")

| Dimension | Score | Evidence |
|---|---|---|
| Distinctiveness | 1 | purple hero gradient `app/page.tsx:14`; eyebrows on 5 of 6 sections (1440 shot) |
| … | | |
| **Total** | **x / 32** | |

## Top three moves
1. <highest leverage change, and which score it moves>
2. …
3. …

## Findings
### P0 — floor
- `SL-NO-REDUCED-MOTION` — … (`file:line`) → fix
### P1 — direction (reflexes without a reason)
### P2 — craft
### P3 — finish

## Not verified
<what could not be checked and why: unrendered, no 390 capture, auth-gated page…>

**Next:** `/design-redesign <path>` for a direction problem | targeted fixes for a craft problem.
```

Priorities: **P0** floor violations; **P1** reflexes without a written reason and anything
scoring 1 on distinctiveness or hierarchy; **P2** craft that a reader would notice; **P3**
finish.

Keep the top-three list to moves that change the character of the page. Twenty small fixes on
a generic page produce a polished generic page.
