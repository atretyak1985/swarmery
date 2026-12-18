# Phase 2 — HTML Renderer (template + build.sh + smoke)

**Repo:** `/Volumes/Work/swarmery` | **Branch:** `feat/architecture-map-skill` (same PR as Phase 1) | **Depends on:** Phase 1 Task 1 (frozen schema) | **Estimate:** 1 d

**Objective:** A deterministic renderer: `build.sh` embeds `architecture-map.json` into a self-contained `map.html.tpl` (awk sentinel substitution — the `mermaid-viewer` house idiom). The viewer delivers the ToDesktop-style experience: layer columns, dependency edges, named flows that highlight a numbered path, module inspector, search, dark/light toggle. No CDN, no build step, works from `file://`.

**Read first:** `plugins/core/skills/mermaid-viewer/scripts/build.sh` (sentinel idiom) and `plugins/core/skills/mermaid-viewer/SKILL.md` (gotchas: payload lives in a typed `<script>`, never in rendered DOM).

---

## Task 1: Fixture

**Files:**
- Create: `.claude/skills/architecture-map/examples/fixture.json`

A minimal valid map (3 layers / 5 modules / 3 flows) used by the smoke test and for visual iteration on the template.

- [ ] **Step 1: Write the fixture**

```json
{
  "schemaVersion": 1,
  "analyzedAt": "2026-07-23",
  "analyzedAtCommit": "0000000fixture",
  "project": {
    "name": "fixture",
    "description": "Tiny synthetic project for renderer smoke tests.",
    "techStack": ["Go", "React", "SQLite"],
    "entryPoints": ["cmd/app/main.go"]
  },
  "layers": [
    { "id": "client", "name": "Client", "description": "User-facing surfaces", "order": 1 },
    { "id": "service", "name": "Service", "description": "HTTP + business logic", "order": 2 },
    { "id": "storage", "name": "Storage", "description": "Persistence", "order": 3 }
  ],
  "modules": [
    { "id": "spa", "name": "SPA", "path": "web/src", "layer": "client", "responsibility": "React dashboard shell.", "dependencies": ["api"], "exports": ["App"], "keyFiles": ["web/src/App.tsx"] },
    { "id": "cli", "name": "CLI", "path": "cmd/app", "layer": "client", "responsibility": "Operator command line.", "dependencies": ["api"], "exports": ["main"], "keyFiles": ["cmd/app/main.go"] },
    { "id": "api", "name": "API", "path": "internal/api", "layer": "service", "responsibility": "HTTP handlers and routing.", "dependencies": ["store"], "exports": ["Routes"], "keyFiles": ["internal/api/routes.go"] },
    { "id": "ingest", "name": "Ingest", "path": "internal/ingest", "layer": "service", "responsibility": "File watcher feeding the store.", "dependencies": ["store"], "exports": ["Run"], "keyFiles": ["internal/ingest/run.go"] },
    { "id": "store", "name": "Store", "path": "internal/store", "layer": "storage", "responsibility": "SQLite access layer.", "dependencies": [], "exports": ["Open", "Query"], "keyFiles": ["internal/store/store.go"] }
  ],
  "flows": [
    { "id": "page-load", "name": "Dashboard page load", "description": "SPA fetches session data.", "steps": [
      { "from": "spa", "to": "api", "action": "GET /api/sessions", "file": "web/src/App.tsx", "payload": "query params" },
      { "from": "api", "to": "store", "action": "Query sessions", "file": "internal/api/routes.go", "payload": "SQL rows" }
    ] },
    { "id": "ingest-tick", "name": "Ingest tick", "description": "Watcher indexes a new transcript.", "steps": [
      { "from": "ingest", "to": "store", "action": "Upsert parsed rows", "file": "internal/ingest/run.go" },
      { "from": "store", "to": "api", "action": "Rows visible to next query", "payload": "committed txn" }
    ] },
    { "id": "cli-query", "name": "CLI query", "description": "Operator lists sessions from the terminal.", "steps": [
      { "from": "cli", "to": "api", "action": "GET /api/sessions", "file": "cmd/app/main.go" },
      { "from": "api", "to": "store", "action": "Query sessions", "file": "internal/api/routes.go" }
    ] }
  ],
  "apis": [ { "method": "GET", "path": "/api/sessions", "handlerFile": "internal/api/routes.go", "description": "List sessions" } ],
  "database": { "engine": "SQLite", "migrationsPath": "internal/store/migrations", "tables": [ { "name": "sessions", "purpose": "one row per session" } ] },
  "externalServices": [],
  "conventions": { "naming": "Go stdlib style", "folderStructure": "cmd/ + internal/ + web/", "patternsUsed": ["embedded SPA"] },
  "importantNotes": ["Synthetic fixture — not a real project."]
}
```

- [ ] **Step 2: Validate the fixture against the Phase 1 validator**

```bash
node .claude/skills/architecture-map/scripts/validate.mjs .claude/skills/architecture-map/examples/fixture.json
# Expected: "✓ valid — 5 modules, 3 layers, 3 flows"
```

- [ ] **Step 3: Commit**

```bash
git add .claude/skills/architecture-map/examples/fixture.json
git commit -m "feat(claude): architecture-map renderer fixture"
```

## Task 2: `build.sh`

**Files:**
- Create: `.claude/skills/architecture-map/scripts/build.sh`

- [ ] **Step 1: Write the script**

```bash
#!/usr/bin/env bash
# build.sh — render architecture-map.json into the self-contained HTML viewer.
#
# Usage: build.sh --json <path> --out <path>
#
# Substitutes the {%%%MAP_JSON%%%} sentinel in templates/map.html.tpl with the
# JSON payload (awk index/substr — literal, regex-safe; the mermaid-viewer
# idiom). "</" is escaped to "<\/" so the payload can never terminate the
# <script> element early ("\/" is a legal JSON escape for "/").

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
TEMPLATE="$SCRIPT_DIR/../templates/map.html.tpl"

json="" out=""
while [ $# -gt 0 ]; do
  case "$1" in
    --json) json="$2"; shift 2 ;;
    --out)  out="$2";  shift 2 ;;
    -h|--help) sed -n '2,5p' "$0"; exit 0 ;;
    *) echo "error: unknown flag: $1" >&2; exit 2 ;;
  esac
done

[ -z "$json" ] && { echo "error: --json is required" >&2; exit 2; }
[ -z "$out"  ] && { echo "error: --out is required"  >&2; exit 2; }
[ -r "$json" ] || { echo "error: cannot read $json" >&2; exit 1; }
[ -r "$TEMPLATE" ] || { echo "error: template not found at $TEMPLATE" >&2; exit 1; }

node -e "JSON.parse(require('fs').readFileSync(process.argv[1],'utf8'))" "$json" \
  || { echo "error: $json is not valid JSON" >&2; exit 1; }

escaped="$(mktemp)"
trap 'rm -f "$escaped"' EXIT
sed 's|</|<\\/|g' "$json" > "$escaped"

awk -v sentinel='{%%%MAP_JSON%%%}' '
  NR == FNR { payload = payload sep $0; sep = "\n"; next }
  {
    p = index($0, sentinel)
    if (p) print substr($0, 1, p - 1) payload substr($0, p + length(sentinel))
    else   print
  }
' "$escaped" "$TEMPLATE" > "$out"

echo "wrote $out"
```

- [ ] **Step 2: `chmod +x .claude/skills/architecture-map/scripts/build.sh`**
- [ ] **Step 3: Lint** — `bash -n` + `shellcheck -S error` on the script. Expected: silent.
- [ ] **Step 4: Commit**

```bash
git add .claude/skills/architecture-map/scripts/build.sh
git commit -m "feat(claude): architecture-map build.sh (awk sentinel render)"
```

## Task 3: The template

**Files:**
- Create: `.claude/skills/architecture-map/templates/map.html.tpl`

Complete file below. Layout: header (identity + search + theme), board of layer columns with an SVG edge overlay, right flows panel, bottom-left inspector.

- [ ] **Step 1: Write the template**

```html
<!doctype html>
<html lang="en" data-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Architecture Map</title>
<style>
:root{
  --bg:#0d1017; --panel:#131722; --card:#1a1f2e; --card-on:#242c42;
  --line:#2a3145; --ink:#e6e9f2; --ink-dim:#9aa3b8; --ink-faint:#6b7386;
  --accent:#f5c451; --accent-ink:#1a1503; --edge:#39415a; --flow:#f5c451;
  --chip:#222941; --mono:ui-monospace,'JetBrains Mono',Menlo,monospace;
  --sans:'Inter',system-ui,-apple-system,sans-serif;
}
html[data-theme="light"]{
  --bg:#f6f7fa; --panel:#ffffff; --card:#ffffff; --card-on:#fff7e0;
  --line:#d9dde8; --ink:#171b26; --ink-dim:#555d70; --ink-faint:#8a91a3;
  --accent:#b8860b; --accent-ink:#fff; --edge:#c3c9d8; --flow:#b8860b; --chip:#eceef5;
}
*{box-sizing:border-box} body{margin:0;background:var(--bg);color:var(--ink);font-family:var(--sans);font-size:14px}
header{display:flex;justify-content:space-between;gap:16px;padding:20px 24px;border-bottom:1px solid var(--line)}
h1{margin:0 0 4px;font-size:20px} #desc{margin:0 0 8px;color:var(--ink-dim);max-width:70ch}
.chips{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:6px}
.chip{background:var(--chip);border:1px solid var(--line);border-radius:20px;padding:2px 10px;font:11px var(--mono)}
.meta{font:11px var(--mono);color:var(--ink-faint)}
.head-right{display:flex;gap:8px;align-items:flex-start}
#search{background:var(--panel);border:1px solid var(--line);border-radius:8px;color:var(--ink);padding:7px 10px;font:12px var(--mono);width:220px;outline:none}
#theme{background:var(--panel);border:1px solid var(--line);border-radius:8px;color:var(--ink);padding:6px 10px;cursor:pointer}
#layout{display:flex;height:calc(100vh - 118px)}
#boardwrap{flex:1;overflow:auto;padding:20px}
#board{position:relative;display:flex;gap:28px;align-items:flex-start;min-width:max-content;padding-bottom:40px}
#edges{position:absolute;inset:0;width:100%;height:100%;pointer-events:none;overflow:visible}
.col{min-width:220px;max-width:250px}
.col h3{margin:0 0 4px;font:600 10.5px var(--mono);letter-spacing:.14em;text-transform:uppercase;color:var(--ink-faint)}
.col p.ldesc{margin:0 0 12px;font-size:11px;color:var(--ink-faint)}
.card{position:relative;background:var(--card);border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin-bottom:12px;cursor:pointer;transition:opacity .15s,border-color .15s,background .15s}
.card b{display:block;font-size:13px}
.card .path{font:10.5px var(--mono);color:var(--ink-faint);word-break:break-all}
.card .resp{margin-top:4px;font-size:11.5px;color:var(--ink-dim)}
.card.on{border-color:var(--flow);background:var(--card-on)}
.card.dim{opacity:.22}
.edge{stroke:var(--edge);stroke-width:1.2;fill:none}
.edge.dim{opacity:.12}
.fedge{stroke:var(--flow);stroke-width:1.8;fill:none}
.fnum circle{fill:var(--flow)} .fnum text{fill:var(--accent-ink);font:700 9px var(--mono);text-anchor:middle;dominant-baseline:central}
#side{width:320px;border-left:1px solid var(--line);background:var(--panel);overflow-y:auto;padding:16px}
#side h2{margin:0 0 10px;font:600 10.5px var(--mono);letter-spacing:.14em;text-transform:uppercase;color:var(--ink-faint)}
.flow{border:1px solid var(--line);border-radius:10px;padding:9px 11px;margin-bottom:8px;cursor:pointer}
.flow.on{border-color:var(--flow)}
.flow b{display:block;font-size:12.5px}
.flow span{font-size:11px;color:var(--ink-dim)}
#clear{margin:4px 0 14px;background:none;border:1px solid var(--line);border-radius:8px;color:var(--ink-dim);padding:5px 10px;cursor:pointer;font-size:11px}
#steps{list-style:none;margin:0;padding:0;counter-reset:st}
#steps li{position:relative;border:1px solid var(--line);border-radius:10px;padding:9px 11px 9px 34px;margin-bottom:8px;counter-increment:st;font-size:11.5px}
#steps li::before{content:counter(st);position:absolute;left:10px;top:10px;width:16px;height:16px;border-radius:50%;background:var(--flow);color:var(--accent-ink);font:700 9.5px var(--mono);display:flex;align-items:center;justify-content:center}
#steps li b{font:600 11px var(--mono)}
#steps li .file,#steps li .payload{display:block;margin-top:3px;font:10.5px var(--mono);color:var(--ink-faint);word-break:break-all}
#inspector{position:fixed;left:20px;bottom:20px;width:340px;max-height:44vh;overflow-y:auto;background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:14px 16px;box-shadow:0 12px 32px rgba(0,0,0,.35);z-index:10}
#inspector h4{margin:0;font-size:14px} #inspector .path{font:10.5px var(--mono);color:var(--ink-faint)}
#inspector h5{margin:10px 0 4px;font:600 10px var(--mono);letter-spacing:.12em;text-transform:uppercase;color:var(--ink-faint)}
#inspector ul{margin:0;padding-left:16px;font:11px var(--mono)}
#inspector p{margin:8px 0 0;font-size:12px;color:var(--ink-dim)}
#inspector button{position:absolute;top:8px;right:10px;background:none;border:none;color:var(--ink-faint);cursor:pointer;font-size:14px}
#ref{padding:8px 24px 40px;border-top:1px solid var(--line)}
#ref details{margin-top:10px;border:1px solid var(--line);border-radius:10px;padding:10px 14px;background:var(--panel)}
#ref summary{cursor:pointer;font:600 11px var(--mono);letter-spacing:.12em;text-transform:uppercase;color:var(--ink-dim)}
#ref table{border-collapse:collapse;margin-top:8px;font:11.5px var(--mono)}
#ref td,#ref th{border:1px solid var(--line);padding:4px 10px;text-align:left}
#ref th{color:var(--ink-faint);font-weight:600}
#ref ul{margin:8px 0 0;padding-left:18px;font-size:12px;color:var(--ink-dim)}
</style>
</head>
<body>
<header>
  <div>
    <h1 id="title"></h1>
    <p id="desc"></p>
    <div id="stack" class="chips"></div>
    <div id="meta" class="meta"></div>
  </div>
  <div class="head-right">
    <input id="search" type="search" placeholder="filter modules…" aria-label="filter modules">
    <button id="theme" title="toggle theme">☾</button>
  </div>
</header>
<div id="layout">
  <main id="boardwrap">
    <div id="board"><svg id="edges" aria-hidden="true"></svg></div>
  </main>
  <aside id="side">
    <h2>Flows</h2>
    <div id="flowlist"></div>
    <button id="clear" hidden>Clear selection</button>
    <h2 id="stepsh" hidden>Steps</h2>
    <ol id="steps"></ol>
  </aside>
</div>
<section id="ref"></section>
<div id="inspector" hidden></div>
<script id="map-data" type="application/json">{%%%MAP_JSON%%%}</script>
<script>
'use strict';
const MAP = JSON.parse(document.getElementById('map-data').textContent);
const $ = (id) => document.getElementById(id);
const board = $('board'), svg = $('edges');
const modById = new Map(MAP.modules.map((m) => [m.id, m]));
const cardEls = new Map();
let activeFlow = null;

// ---- header ----
$('title').textContent = MAP.project.name + ' — Architecture & Flows';
document.title = $('title').textContent;
$('desc').textContent = MAP.project.description;
$('stack').innerHTML = MAP.project.techStack.map((t) => `<span class="chip">${esc(t)}</span>`).join('');
$('meta').textContent = `analyzed ${MAP.analyzedAt} @ ${MAP.analyzedAtCommit.slice(0, 10)} · ${MAP.modules.length} modules · ${MAP.flows.length} flows`;

// ---- board ----
for (const layer of [...MAP.layers].sort((a, b) => a.order - b.order)) {
  const col = document.createElement('div');
  col.className = 'col';
  col.innerHTML = `<h3>${esc(layer.name)}</h3><p class="ldesc">${esc(layer.description || '')}</p>`;
  for (const m of MAP.modules.filter((x) => x.layer === layer.id)) {
    const card = document.createElement('div');
    card.className = 'card';
    card.dataset.id = m.id;
    card.innerHTML = `<b>${esc(m.name)}</b><span class="path">${esc(m.path)}</span><div class="resp">${esc(m.responsibility)}</div>`;
    card.addEventListener('click', (e) => { e.stopPropagation(); inspect(m); });
    col.appendChild(card);
    cardEls.set(m.id, card);
  }
  board.appendChild(col);
}

// ---- flows panel ----
for (const f of MAP.flows) {
  const el = document.createElement('div');
  el.className = 'flow';
  el.dataset.id = f.id;
  el.innerHTML = `<b>${esc(f.name)}</b><span>${esc(f.description)}</span>`;
  el.addEventListener('click', () => selectFlow(activeFlow === f.id ? null : f.id));
  $('flowlist').appendChild(el);
}
$('clear').addEventListener('click', () => selectFlow(null));

function selectFlow(id) {
  activeFlow = id;
  document.querySelectorAll('.flow').forEach((el) => el.classList.toggle('on', el.dataset.id === id));
  $('clear').hidden = $('stepsh').hidden = id === null;
  const steps = $('steps');
  steps.innerHTML = '';
  const flow = MAP.flows.find((f) => f.id === id);
  const involved = new Set();
  if (flow) for (const s of flow.steps) {
    involved.add(s.from); involved.add(s.to);
    const li = document.createElement('li');
    li.innerHTML = `<b>${esc(name(s.from))} → ${esc(name(s.to))}</b><div>${esc(s.action)}</div>` +
      (s.file ? `<span class="file">${esc(s.file)}</span>` : '') +
      (s.payload ? `<span class="payload">⇢ ${esc(s.payload)}</span>` : '');
    steps.appendChild(li);
  }
  for (const [mid, el] of cardEls) {
    el.classList.toggle('on', involved.has(mid));
    el.classList.toggle('dim', flow !== undefined && flow !== null && !involved.has(mid));
  }
  draw();
}

// ---- search ----
$('search').addEventListener('input', (e) => {
  const q = e.target.value.trim().toLowerCase();
  for (const [mid, el] of cardEls) {
    const m = modById.get(mid);
    const hit = q === '' || (m.name + ' ' + m.path + ' ' + m.responsibility).toLowerCase().includes(q);
    el.classList.toggle('dim', q !== '' ? !hit : activeFlow !== null && !el.classList.contains('on'));
  }
  draw();
});

// ---- inspector ----
function inspect(m) {
  const box = $('inspector');
  const list = (title, items) => (items && items.length)
    ? `<h5>${title}</h5><ul>${items.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>` : '';
  box.innerHTML = `<button id="insx">✕</button><h4>${esc(m.name)}</h4><span class="path">${esc(m.path)}</span>` +
    `<p>${esc(m.responsibility)}</p>` +
    list('Key files', m.keyFiles) + list('Exports', m.exports) +
    list('Depends on', (m.dependencies || []).map(name));
  box.hidden = false;
  $('insx').addEventListener('click', () => { box.hidden = true; });
}
document.body.addEventListener('click', () => { $('inspector').hidden = true; });

// ---- edges ----
function anchor(el, side) {
  const b = el.getBoundingClientRect(), r = board.getBoundingClientRect();
  return { x: (side === 'l' ? b.left : b.right) - r.left, y: b.top - r.top + b.height / 2 };
}
function curve(a, b) {
  const dx = Math.max(36, Math.abs(b.x - a.x) / 2);
  return `M ${a.x} ${a.y} C ${a.x + dx} ${a.y}, ${b.x - dx} ${b.y}, ${b.x} ${b.y}`;
}
function link(fromId, toId) {
  const fe = cardEls.get(fromId), te = cardEls.get(toId);
  if (!fe || !te) return null;
  const f = anchor(fe, 'r'), t = anchor(te, 'l');
  if (t.x < f.x) return curve(anchor(fe, 'l'), anchor(te, 'r'));
  return curve(f, t);
}
function draw() {
  svg.setAttribute('width', board.scrollWidth);
  svg.setAttribute('height', board.scrollHeight);
  svg.innerHTML = '';
  const ns = 'http://www.w3.org/2000/svg';
  const flow = MAP.flows.find((f) => f.id === activeFlow);
  for (const m of MAP.modules) for (const d of m.dependencies || []) {
    const dPath = link(m.id, d);
    if (!dPath) continue;
    const p = document.createElementNS(ns, 'path');
    p.setAttribute('d', dPath);
    p.setAttribute('class', 'edge' + (flow ? ' dim' : ''));
    svg.appendChild(p);
  }
  if (!flow) return;
  flow.steps.forEach((s, i) => {
    const dPath = link(s.from, s.to);
    if (!dPath) return;
    const p = document.createElementNS(ns, 'path');
    p.setAttribute('d', dPath);
    p.setAttribute('class', 'fedge');
    svg.appendChild(p);
    const mid = p.getPointAtLength(p.getTotalLength() / 2);
    const g = document.createElementNS(ns, 'g');
    g.setAttribute('class', 'fnum');
    g.innerHTML = `<circle cx="${mid.x}" cy="${mid.y}" r="8"></circle><text x="${mid.x}" y="${mid.y}">${i + 1}</text>`;
    svg.appendChild(g);
  });
}
let raf = 0;
window.addEventListener('resize', () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(draw); });
requestAnimationFrame(draw);

// ---- theme ----
const saved = localStorage.getItem('am-theme');
if (saved) document.documentElement.dataset.theme = saved;
syncThemeGlyph();
$('theme').addEventListener('click', () => {
  const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
  document.documentElement.dataset.theme = next;
  localStorage.setItem('am-theme', next);
  syncThemeGlyph();
});
function syncThemeGlyph() { $('theme').textContent = document.documentElement.dataset.theme === 'dark' ? '☀' : '☾'; }

// ---- reference (APIs / database / external services / notes) ----
(function renderRef() {
  const parts = [];
  if ((MAP.apis || []).length) {
    parts.push(`<details open><summary>API endpoints (${MAP.apis.length})</summary><table><tr><th>Method</th><th>Path</th><th>Handler</th><th>Description</th></tr>` +
      MAP.apis.map((a) => `<tr><td>${esc(a.method)}</td><td>${esc(a.path)}</td><td>${esc(a.handlerFile || '')}</td><td>${esc(a.description || '')}</td></tr>`).join('') + '</table></details>');
  }
  const db = MAP.database;
  if (db && (db.engine || (db.tables || []).length)) {
    parts.push(`<details><summary>Database — ${esc(db.engine || 'unknown')}${db.migrationsPath ? ' · ' + esc(db.migrationsPath) : ''}</summary><table><tr><th>Table</th><th>Purpose</th></tr>` +
      (db.tables || []).map((t) => `<tr><td>${esc(t.name)}</td><td>${esc(t.purpose || '')}</td></tr>`).join('') + '</table></details>');
  }
  if ((MAP.externalServices || []).length) {
    parts.push(`<details><summary>External services (${MAP.externalServices.length})</summary><table><tr><th>Service</th><th>Purpose</th><th>Used by</th></tr>` +
      MAP.externalServices.map((s) => `<tr><td>${esc(s.name)}</td><td>${esc(s.purpose)}</td><td>${esc((s.usedBy || []).map(name).join(', '))}</td></tr>`).join('') + '</table></details>');
  }
  const conv = MAP.conventions;
  if (conv && (conv.naming || conv.folderStructure || (conv.patternsUsed || []).length)) {
    parts.push(`<details><summary>Conventions</summary><ul>` +
      (conv.naming ? `<li>Naming: ${esc(conv.naming)}</li>` : '') +
      (conv.folderStructure ? `<li>Folders: ${esc(conv.folderStructure)}</li>` : '') +
      (conv.patternsUsed || []).map((x) => `<li>${esc(x)}</li>`).join('') + '</ul></details>');
  }
  if ((MAP.importantNotes || []).length) {
    parts.push(`<details open><summary>Important notes</summary><ul>` +
      MAP.importantNotes.map((x) => `<li>${esc(x)}</li>`).join('') + '</ul></details>');
  }
  document.getElementById('ref').innerHTML = parts.join('');
})();

function name(id) { const m = modById.get(id); return m ? m.name : id; }
function esc(s) { return String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])); }
</script>
</body>
</html>
```

- [ ] **Step 2: Commit**

```bash
git add .claude/skills/architecture-map/templates/map.html.tpl
git commit -m "feat(claude): architecture-map self-contained viewer template (layers, flows, inspector)"
```

## Task 4: Smoke test

**Files:**
- Create: `.claude/skills/architecture-map/scripts/test.sh`

- [ ] **Step 1: Write the smoke** (round-trips the fixture through build.sh and re-extracts the payload):

```bash
#!/usr/bin/env bash
# test.sh — build the fixture and verify the output embeds a parseable payload.
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

bash "$SCRIPT_DIR/build.sh" \
  --json "$SCRIPT_DIR/../examples/fixture.json" \
  --out  "$tmp/map.html"

grep -q 'id="map-data"' "$tmp/map.html" || { echo "FAIL: map-data script missing"; exit 1; }
grep -q '{%%%MAP_JSON%%%}' "$tmp/map.html" && { echo "FAIL: sentinel not substituted"; exit 1; }

node - "$tmp/map.html" <<'EOF'
const { readFileSync } = require('node:fs');
const html = readFileSync(process.argv[2], 'utf8');
const m = html.match(/<script id="map-data" type="application\/json">([\s\S]*?)<\/script>/);
if (!m) { console.error('FAIL: cannot extract payload'); process.exit(1); }
const map = JSON.parse(m[1].replace(/<\\\//g, '</'));
if (map.modules.length !== 5 || map.flows.length !== 3) {
  console.error('FAIL: payload mismatch'); process.exit(1);
}
console.log('payload round-trip OK');
EOF
echo "PASS"
```

- [ ] **Step 2: Run it**

```bash
chmod +x .claude/skills/architecture-map/scripts/test.sh
bash .claude/skills/architecture-map/scripts/test.sh
# Expected: "wrote …/map.html", "payload round-trip OK", "PASS"
```

- [ ] **Step 3: Visual check.** Build the fixture to a temp file, open it in a browser (or via the `core:browser-verification` skill with a `python3 -m http.server` root): dark theme by default, three columns, flow click highlights cards + numbered gold edges + steps panel, search dims non-matches, card click opens inspector, theme toggle persists after reload, Reference section below the board lists the fixture's API endpoint + database table + notes.
- [ ] **Step 4: Lint + commit**

```bash
find .claude/skills/architecture-map -name '*.sh' -exec bash -n {} \; -exec shellcheck -S error {} \;
git add .claude/skills/architecture-map/scripts/test.sh
git commit -m "feat(claude): architecture-map renderer smoke test"
```

## Task 5: Dogfood render + PR

- [ ] **Step 1:** After Phase 1 Task 4 produced swarmery's JSON: `bash .claude/skills/architecture-map/scripts/build.sh --json architecture-out/architecture-map.json --out architecture-out/architecture-map.html` and eyeball it in a browser.
- [ ] **Step 2:** Push `feat/architecture-map-skill`, open PR titled `feat(claude): project-local /architecture-map skill (schema, validator, renderer)`. CI to watch: JSON validation, shellcheck, `scan-flavor.sh`.

## Copy-paste agent prompt (Tasks 1–4)

```text
Repo: /Volumes/Work/swarmery, branch feat/architecture-map-skill (Phase 1 commits already on it).
Read first: plugins/core/skills/mermaid-viewer/scripts/build.sh (sentinel idiom),
.claude/skills/architecture-map/schema/architecture-map.schema.json (the contract),
.claude/skills/architecture-map/scripts/validate.mjs.

All file contents are fully specified in
swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-map/plan/phase-2-html-renderer.md — follow verbatim:
1. Create examples/fixture.json (Task 1), validate it with validate.mjs, commit.
2. Create scripts/build.sh (Task 2), chmod +x, bash -n + shellcheck -S error, commit.
3. Create templates/map.html.tpl (Task 3), commit.
4. Create scripts/test.sh (Task 4), run it, commit.

Verification to report back: validator output on the fixture, test.sh full output
(must end PASS), shellcheck output (empty), the four commit SHAs, and a
screenshot (or DOM-snapshot description) of the built fixture map with one flow
selected showing numbered edges + steps panel.
Do NOT touch plugins/** or tools/swarmery/**.
```

## Acceptance criteria

- [ ] `test.sh` PASSes; sentinel gone from output; embedded payload parses back to the fixture.
- [ ] Built fixture HTML works from `file://` with zero network requests (check devtools Network tab: empty).
- [ ] Flow selection: involved cards highlighted, others dimmed, gold numbered edges, ordered steps panel with file anchors; Clear selection restores.
- [ ] Search, inspector, and persisted dark/light toggle all work.
- [ ] `shellcheck -S error` silent on both new scripts; `scan-flavor.sh` still "✓ clean".
