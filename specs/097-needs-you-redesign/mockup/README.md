# Mockup — «Потребує вас» as approved

The design source of truth for this plan: the claude.ai artifact "Макет
сторінки фази", artboard «Потребує вас (новий)», exported so an agent can open
it without claude.ai.

- `needs-you.html` — clickable (list rows, options, «можуть зачекати», the
  agent's text). State can be set from the URL: `?sel=0|1|2` (decision /
  merge / question), `?opt=0|1|2`, `?waitOpen=true`, `?agentOpen=true`.
- `decision.png`, `decision-own-answer.png`, `merge.png`, `question.png`,
  `can-wait-open.png` — 1440×940 screenshots of those states.
- `runtime.js` — a small renderer for the `sc-for` / `sc-if` / `{{hole}}`
  template; no network, no build.

Every size and colour is an inline `style=""`; read them for exact values.
Colour map: #0e0f12 bg · #131519 surface · #1a1c22 surface2 · #23262e line ·
#30343d line-strong · #ece7df ink · #c9cdd4 ink-2 · #8b8f99 ink-dim ·
#5c616b ink-faint · #e8a13a brand · #58c08a green · #e5675f red ·
#6fa8dc blue. The data is an example; layout, order, copy style and colours
are what must match.
