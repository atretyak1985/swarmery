# Mockup — the phase page as approved

This folder is the design source of truth for phases 8–15. It is the same
mockup as the claude.ai artifact "Макет сторінки фази", exported so an agent
can open it without claude.ai.

- `phase-page.html` — the phase page alone, clickable (tabs, plain/technical
  toggle, criteria filter). Open with `?tab=overview|crit|runs|forecast|doc`.
- `phase-page-in-app.html` — the same page inside the dashboard shell
  (sidebar, plans list, status bar).
- `tab-*.png`, `in-app.png` — 1440 px wide screenshots of each tab.
- `runtime.js` — a 60-line renderer for the `sc-for` / `sc-if` / `{{hole}}`
  template; no network, no build.

Open it: `npx playwright screenshot "file://$PWD/phase-page.html?tab=runs" /tmp/runs.png`
or any browser via `file://`. Every colour, size and gap in the page is an
inline style: read the `style=""` attributes for exact values (the token map
is in `specs/001-phase-page-redesign/phase-8-mockup-harness.md`).

Data in the mockup is an example (phase 13 of another plan). The layout,
block order, headings, typography and colours are what must match; the
numbers come from the real phase.
