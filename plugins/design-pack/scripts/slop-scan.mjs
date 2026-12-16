#!/usr/bin/env node
// slop-scan.mjs — static scan for the default habits that make a UI read as
// machine-made, plus the accessibility floor a redesign must never drop.
//
// Deliberately dependency-free and browser-free: it reads source text (HTML,
// CSS, JSX/TSX, Vue, Svelte, Astro) and reports findings by rule id, so the
// design-studio skill has a deterministic first pass before any judgement is
// spent. It is a smoke detector, not a verdict: a finding is a question the
// design has to answer ("why is this here?"), and a clean scan proves nothing
// about quality on its own. The rule ids match references/slop-catalog.md.
//
//   node slop-scan.mjs <file-or-dir>... [--json] [--strict] [--max-files N]
//
// Tiers:
//   floor   never ships (focus, reduced motion, unverifiable claims)
//   reflex  a model default; allowed only with a reason written into DESIGN.md
//   info    worth a look, never blocks
//
// Exit codes: 0 no floor findings (and, with --strict, no reflex findings)
//             1 findings at the blocking tier
//             2 bad arguments / unreadable input

import fs from 'node:fs';
import path from 'node:path';

const USAGE = `usage: slop-scan.mjs <file-or-dir>... [--json] [--strict] [--max-files N]

  --json          machine-readable report on stdout
  --strict        reflex findings also fail the run (exit 1)
  --max-files N   stop after N files, default 2000`;

const EXTS = new Set(['.html', '.htm', '.css', '.scss', '.sass', '.less', '.jsx', '.tsx', '.js', '.ts', '.vue', '.svelte', '.astro', '.mdx']);
const SKIP_DIRS = new Set(['node_modules', '.git', 'dist', 'build', '.next', '.nuxt', '.svelte-kit', '.astro', 'coverage', 'out', 'vendor', '.design-verify', '.design-studio']);

/* ── rules ─────────────────────────────────────────────────────────────────
   Each line rule: { id, tier, title, re, why }. `re` is tested per line.
   File rules see the whole text; global rules see every file at once. */

const PURPLE = '(?:purple|violet|indigo|fuchsia)';
const COOL = '(?:blue|indigo|cyan|sky|pink|purple|violet)';

const LINE_RULES = [
  {
    id: 'SL-GRAD-PURPLE',
    tier: 'reflex',
    title: 'purple/violet-to-blue gradient',
    re: new RegExp(`\\bfrom-${PURPLE}-\\d{2,3}\\b[^"'\`]*\\b(?:via|to)-${COOL}-\\d{2,3}\\b|linear-gradient\\([^)]*(?:#(?:6366f1|7c3aed|8b5cf6|a855f7|9333ea|4f46e5)|purple|violet|indigo)[^)]*\\)`, 'i'),
    why: 'the single most recognised AI-generated hero treatment',
  },
  {
    id: 'SL-GRAD-TEXT',
    tier: 'reflex',
    title: 'gradient-filled headline text',
    re: /\bbg-clip-text\b[^"'`]*\btext-transparent\b|\btext-transparent\b[^"'`]*\bbg-clip-text\b|-webkit-background-clip:\s*text/i,
    why: 'decoration standing in for hierarchy; usually paired with SL-GRAD-PURPLE',
  },
  {
    id: 'SL-DEFAULT-ACCENT',
    tier: 'reflex',
    title: 'framework-default accent colour',
    re: /\b(?:bg|text|border|ring|from|to)-(?:indigo|violet)-(?:500|600|700)\b|#(?:4f46e5|6366f1)\b/i,
    why: 'the palette nobody chose; the accent should come from the subject (direction-method.md §3)',
  },
  {
    id: 'SL-EYEBROW',
    tier: 'reflex',
    title: 'tracked-out uppercase eyebrow label',
    re: /\buppercase\b[^"'`]*\btracking-(?:wide|wider|widest|\[0\.[1-9])|\btracking-(?:wider|widest)\b[^"'`]*\buppercase\b/,
    why: 'a label above every heading is a template reflex, not information',
  },
  {
    id: 'SL-TRANSITION-ALL',
    tier: 'reflex',
    title: 'transition on every property',
    re: /transition:\s*all\b|\btransition-all\b/,
    why: 'animates layout by accident and signals motion that was never designed',
  },
  {
    id: 'SL-GLOW-BLOB',
    tier: 'reflex',
    title: 'blurred glow blob behind content',
    re: /\bblur-(?:2xl|3xl|\[\d{2,}px\])\b[^"'`]*\brounded-full\b|\brounded-full\b[^"'`]*\bblur-(?:2xl|3xl|\[\d{2,}px\])\b/,
    why: 'ambient colour with nothing to say; a stock filler for empty space',
  },
  {
    id: 'SL-GLASS',
    tier: 'info',
    title: 'frosted-glass panel',
    re: /\bbackdrop-blur(?:-\w+)?\b[^"'`]*\bbg-white\/(?:5|10|20)\b|\bbg-white\/(?:5|10|20)\b[^"'`]*\bbackdrop-blur/,
    why: 'fine when the layer below matters; slop when it is the default card',
  },
  {
    id: 'SL-COPY',
    tier: 'reflex',
    title: 'stock marketing verb',
    re: /\b(?:empower(?:s|ing)?|unlock (?:the|your)|supercharge|seamless(?:ly)?|revolutioni[sz]e|elevate your|transform (?:the way|your)|next-level|cutting-edge|game-?chang(?:er|ing)|all-in-one|effortless(?:ly)?|world-class|streamline your|unleash)\b/i,
    why: 'copy that could sit on any product says nothing about this one',
  },
  {
    id: 'SL-CLAIM',
    tier: 'floor',
    title: 'social-proof figure that must be verified',
    re: /\btrusted by\s+[\d,.]+\s*[kKmM]?\+?|\b[\d,.]+\s*[kKmM]\+?\s+(?:users|customers|teams|developers|companies)\b|★★★★★|\b(?:4\.9|5\.0)\s*\/\s*5\b/,
    why: 'invented metrics and ratings are the floor: keep only what the operator can source',
  },
  {
    id: 'SL-OUTLINE-NONE',
    tier: 'floor',
    title: 'focus outline removed',
    re: /outline:\s*(?:none|0)\b|\boutline-none\b/,
    why: 'only acceptable when this file also defines a visible :focus-visible style',
  },
];

const FONT_DEFAULTS = ['inter', 'roboto', 'open sans', 'poppins', 'montserrat', 'lato', 'arial', 'helvetica', 'system-ui', '-apple-system', 'segoe ui', 'nunito', 'sans-serif'];
// The second wave: what models reach for once told "not Inter". Not banned —
// flagged so the choice is made on purpose rather than by the next reflex.
const FONT_FASHIONABLE = ['space grotesk', 'instrument serif', 'playfair display', 'fraunces', 'dm sans', 'plus jakarta sans', 'geist', 'manrope', 'outfit'];

const EMOJI = /[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}]/u;

/* ── walk ──────────────────────────────────────────────────────────────── */

function parseCli(argv) {
  const opts = { json: false, strict: false, maxFiles: 2000, targets: [] };
  for (let i = 0; i < argv.length; i += 1) {
    const a = argv[i];
    if (a === '--json') opts.json = true;
    else if (a === '--strict') opts.strict = true;
    else if (a === '--max-files') {
      const n = Number.parseInt(argv[++i] ?? '', 10);
      if (!Number.isFinite(n) || n < 1) usage('--max-files needs a positive integer');
      opts.maxFiles = n;
    } else if (a === '-h' || a === '--help') {
      process.stdout.write(`${USAGE}\n`);
      process.exit(0);
    } else if (a.startsWith('--')) usage(`unknown flag ${a}`);
    else opts.targets.push(a);
  }
  if (opts.targets.length === 0) usage('at least one file or directory is required');
  return opts;
}

function usage(msg) {
  process.stderr.write(`slop-scan: ${msg}\n${USAGE}\n`);
  process.exit(2);
}

function collect(targets, maxFiles) {
  const files = [];
  const visit = (p) => {
    if (files.length >= maxFiles) return;
    let st;
    try {
      st = fs.statSync(p);
    } catch {
      usage(`cannot read ${p}`);
    }
    if (st.isDirectory()) {
      if (SKIP_DIRS.has(path.basename(p))) return;
      for (const name of fs.readdirSync(p).sort()) visit(path.join(p, name));
    } else if (st.isFile() && EXTS.has(path.extname(p).toLowerCase()) && !/\.min\.(?:js|css)$/.test(p)) {
      files.push(p);
    }
  };
  for (const t of targets) visit(t);
  return files;
}

/* ── scan ──────────────────────────────────────────────────────────────── */

function scan(files) {
  const findings = [];
  const add = (f) => findings.push(f);
  const fontFamilies = new Map(); // family -> first location
  let motionUsed = null;
  let reducedMotionHandled = false;
  let cardRecipe = [];
  let emoji = [];

  for (const file of files) {
    const text = fs.readFileSync(file, 'utf8');
    const lines = text.split(/\r?\n/);
    // Any focus treatment counts — a ring, an outline, a border or background
    // shift on focus. The rule only catches outlines removed with nothing in their place.
    const hasFocusVisible = /focus-visible|:focus\b|\bfocus(?:-within)?:|focus-within/.test(text);
    if (/prefers-reduced-motion|motion-reduce:|motion-safe:|useReducedMotion/.test(text)) reducedMotionHandled = true;

    lines.forEach((line, idx) => {
      const at = { file, line: idx + 1 };
      for (const r of LINE_RULES) {
        if (!r.re.test(line)) continue;
        // tabindex=-1 marks a programmatic focus target (a drawer, a detail pane), not a control.
        if (r.id === 'SL-OUTLINE-NONE' && (hasFocusVisible || /tab[iI]ndex=\{?["']?-1/.test(line))) continue;
        add({ id: r.id, tier: r.tier, title: r.title, why: r.why, ...at, excerpt: line.trim().slice(0, 160) });
      }
      // font-family declarations, CSS or Tailwind theme config
      const ff = line.match(/font-family:\s*([^;}{]+)|fontFamily\s*:\s*[{[]?\s*(?:\w+\s*:\s*)?\[?([^\]}]+)/i);
      if (ff) {
        const first = (ff[1] || ff[2] || '').split(',')[0].replace(/["'`]/g, '').trim().toLowerCase();
        if (first && !first.startsWith('var(') && !fontFamilies.has(first)) fontFamilies.set(first, at);
      }
      const gf = line.match(/fonts\.googleapis\.com\/css2?\?family=([A-Za-z+]+)/);
      if (gf) {
        const fam = gf[1].replace(/\+/g, ' ').toLowerCase();
        if (!fontFamilies.has(fam)) fontFamilies.set(fam, at);
      }
      const nf = line.match(/import\s*{\s*([A-Z][A-Za-z_]+)[^}]*}\s*from\s*['"]next\/font\/google['"]/);
      if (nf) {
        const fam = nf[1].replace(/_/g, ' ').toLowerCase();
        if (!fontFamilies.has(fam)) fontFamilies.set(fam, at);
      }
      if (/\brounded-(?:xl|2xl|3xl)\b/.test(line) && /\bshadow-(?:md|lg|xl|2xl)\b/.test(line)) cardRecipe.push(at);
      if (/@keyframes|\banimate-\w|framer-motion|\bmotion\.\w+|gsap/.test(line) && !motionUsed) motionUsed = at;
      if (!/\.(?:css|scss|sass|less)$/.test(file) && EMOJI.test(line) && !/^\s*(?:\/\/|\/\*|\*|<!--)/.test(line)) emoji.push(at);
    });
  }

  // fonts: every declared primary family is a default → the type was never chosen
  if (fontFamilies.size > 0) {
    const fams = [...fontFamilies.keys()];
    if (fams.every((f) => FONT_DEFAULTS.includes(f))) {
      const at = fontFamilies.values().next().value;
      add({ id: 'SL-FONT-DEFAULT', tier: 'reflex', title: 'only default typefaces declared', why: `families seen: ${fams.join(', ')} — typography carries most of a page's voice`, ...at, excerpt: fams.join(', ') });
    }
    for (const f of fams.filter((x) => FONT_FASHIONABLE.includes(x))) {
      add({ id: 'SL-FONT-FASHION', tier: 'info', title: `second-wave default typeface: ${f}`, why: 'what models pick once told "not Inter"; keep it only if the direction names why', ...fontFamilies.get(f), excerpt: f });
    }
  }
  if (cardRecipe.length >= 3) {
    add({ id: 'SL-CARD-RECIPE', tier: 'reflex', title: `rounded-xl+shadow card recipe repeated ${cardRecipe.length}×`, why: 'one card recipe for every surface flattens hierarchy; surfaces should differ by role', ...cardRecipe[0], excerpt: `${cardRecipe.length} occurrences` });
  }
  if (emoji.length >= 3) {
    add({ id: 'SL-EMOJI-ICON', tier: 'reflex', title: `emoji used as UI glyphs (${emoji.length} lines)`, why: 'emoji as feature icons is a placeholder that shipped', ...emoji[0], excerpt: `${emoji.length} lines` });
  }
  if (motionUsed && !reducedMotionHandled) {
    add({ id: 'SL-NO-REDUCED-MOTION', tier: 'floor', title: 'motion without a reduced-motion path', why: 'animation is present and nothing honours prefers-reduced-motion', ...motionUsed, excerpt: 'no prefers-reduced-motion / motion-reduce anywhere in the scanned set' });
  }
  return findings;
}

/* ── report ────────────────────────────────────────────────────────────── */

const opts = parseCli(process.argv.slice(2));
const files = collect(opts.targets, opts.maxFiles);
const findings = scan(files);
const count = (t) => findings.filter((f) => f.tier === t).length;
const summary = { files: files.length, floor: count('floor'), reflex: count('reflex'), info: count('info') };
const blocking = summary.floor > 0 || (opts.strict && summary.reflex > 0);

if (opts.json) {
  process.stdout.write(`${JSON.stringify({ summary, findings }, null, 2)}\n`);
} else {
  const rel = (f) => path.relative(process.cwd(), f) || f;
  for (const tier of ['floor', 'reflex', 'info']) {
    const group = findings.filter((f) => f.tier === tier);
    if (group.length === 0) continue;
    process.stdout.write(`\n${tier.toUpperCase()} (${group.length})\n`);
    for (const f of group) {
      process.stdout.write(`  ${f.id}  ${rel(f.file)}:${f.line}  ${f.title}\n      ${f.why}\n`);
    }
  }
  process.stdout.write(`\nslop-scan: ${summary.files} files · floor ${summary.floor} · reflex ${summary.reflex} · info ${summary.info} → ${blocking ? 'FAIL' : 'pass'}\n`);
}
process.exit(blocking ? 1 : 0);
