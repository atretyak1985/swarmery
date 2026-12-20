# Side by side: the app and the mockup

Each PNG is the app on the left (`tools/swarmery/web`, mock mode, `uk` locale,
`node scripts/needs-you-shots.mjs`, 1440×940) and the mockup on the right
(`mockup/<state>.png`). Made 2026-12-20 for phase 6.

Common to every state, not fixed (outside this plan's files):

- The app shell around the page (sidebar header «Усі проєкти», its icons and
  footer, no bottom status bar) is the real shell; the mockup draws its own.
- Fonts: the app's bundled fonts against the mockup's Google Fonts; widths of
  mono text differ by a few pixels.
- The list group heads read «МОЖУТЬ ЗАЧЕКАТИ 8», without the mockup's « · »
  between label and count: the shared `ListGroup` head draws every place's groups
  that way.
- The merge row's button and the merge card's button say «Запушити й відкрити CR»
  (the dashboard's own wording for this action everywhere, `actionLabel` with
  neutral change-request terms), where the mockup says «надіслати гілку й
  відкрити PR».
- Data differs where the mock fixtures differ from the mockup's example (counts
  8/198 vs 6/200, $ today).

## decision — matches, with differences

- Explanation paragraph: the app says the generic «Фазу зупинено, доки ви не
  відповісте…»; the mockup shows a decision-specific explanation the daemon does
  not produce (D-2 gives headline, evidence and recommendation only).
- Breadcrumb lacks the mockup's tab segment («Runs tab»): the needs-you DTO has no
  source for it (phase 4 note).
- Pipeline step meta: the app shows `churn` under «Тести спершу» and nothing under
  «Залежності»/«Реалізація»; the mockup shows «фази 1–3», «зупинено · churn»,
  «2 коміти», «після рішення». Driven by `phasePipelineModel` (plan 001).
- The main button repeats the pick («Відповісти: Це хибна тривога…»), the mockup
  shows «Відповісти ⏎»: the pick-on-the-button rule of every decision card.
- The folded explanation row has no right-aligned «хід 85».
- The decision row's title is the full headline, cut by width; the mockup's row
  shows a shorter wording of the same question.

## decision-own-answer — matches, with differences

- As «decision», plus: the own-answer card's sub-line and the textarea
  placeholder are the form's own wording (`usePhaseDecisionAnswer`), not the
  mockup's example text; the mockup has the agent explanation unfolded.

## merge — matches

- Only the button wording above and the font/shell notes.

## question — matches, with differences

- The list row's grey line is the project («Swarmery») and the preview; the
  mockup's example has «налаштування · радник» / «вирішіть один раз, далі саме»
  (example data with no field behind it).

## can-wait-open — matches, with differences

- The opened section lists the mock's eight items (an account notice and a lesson
  besides the merged repeats); the mockup's example has only the merged repeats.
- The merged row's summary reads «6 типів · 214 разів · радник помітив» without
  «за 7 днів»: the advisor's window is 14 days (`internal/advisor/rules.go`
  `WindowDays`), so the app does not claim seven.
