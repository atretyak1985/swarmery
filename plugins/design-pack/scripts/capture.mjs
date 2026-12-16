#!/usr/bin/env node
// capture.mjs — read-only screenshots and a style census of a page, for the
// design-studio skill's critique.
//
// A critique judged from source text alone misses what the reader actually
// sees: the fold, the rhythm, the type at real size. This script renders the
// target in the pack's pinned browser at three widths and writes full-page
// screenshots plus a census of what the page resolves to — how many families,
// sizes, colours and radii are really in use. It never clicks, types or submits
// anything, and it writes only under --out.
//
//   node capture.mjs --target <url|file.html|dir|file.zip>
//                    [--out .design-studio/shots] [--viewports 1440x900,768x1024,390x844]
//                    [--no-census]
//
// Exit codes: 0 ok | 1 bad arguments/input | 2 render failure | 3 runtime not prepared.

import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

import {
  EXIT,
  die,
  ensureRuntime,
  launchChromium,
  openPage,
  parseArgs,
  parseViewport,
  resolveDesignInput,
  writeJson,
} from './runtime.mjs';

const USAGE = `usage: capture.mjs --target <url|file.html|dir|file.zip> [options]

  --target <x>        http(s) URL, or a local .html file / directory / .zip  (required)
  --out <dir>         output directory, default .design-studio/shots
  --viewports <list>  comma-separated WxH list, default 1440x900,768x1024,390x844
  --no-census         screenshots only, skip census.json`;

const args = parseArgs(
  process.argv.slice(2),
  {
    '--target': { type: 'value' },
    '--out': { type: 'value', default: '.design-studio/shots' },
    '--viewports': { type: 'value', default: '1440x900,768x1024,390x844' },
    '--no-census': { type: 'flag' },
  },
  USAGE,
);
if (!args.target) die(EXIT.USAGE, `--target is required\n\n${USAGE}`);

const viewports = args.viewports.split(',').map((v) => parseViewport(v, USAGE));

let url;
let cleanup = () => {};
if (/^https?:\/\//i.test(args.target)) {
  url = args.target;
} else {
  const resolved = resolveDesignInput(args.target);
  url = pathToFileURL(resolved.html).href;
  cleanup = resolved.cleanup;
}

/* Runs inside the page: what the reader is actually shown, counted. */
function census() {
  const tally = () => new Map();
  const bump = (m, k) => k && m.set(k, (m.get(k) || 0) + 1);
  const families = tally();
  const sizes = tally();
  const colors = tally();
  const backgrounds = tally();
  const radii = tally();
  const shadows = tally();
  let visible = 0;
  for (const el of document.body.querySelectorAll('*')) {
    const r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) continue;
    const cs = getComputedStyle(el);
    if (cs.visibility === 'hidden' || cs.display === 'none') continue;
    visible += 1;
    const hasText = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
    if (hasText) {
      bump(families, cs.fontFamily.split(',')[0].replace(/["']/g, '').trim());
      bump(sizes, cs.fontSize);
      bump(colors, cs.color);
    }
    if (cs.backgroundColor !== 'rgba(0, 0, 0, 0)') bump(backgrounds, cs.backgroundColor);
    if (cs.backgroundImage.includes('gradient')) bump(backgrounds, 'gradient');
    if (cs.borderTopLeftRadius !== '0px') bump(radii, cs.borderTopLeftRadius);
    if (cs.boxShadow !== 'none') bump(shadows, cs.boxShadow);
  }
  const top = (m) => [...m.entries()].sort((a, b) => b[1] - a[1]).map(([value, count]) => ({ value, count }));
  const h1 = document.querySelector('h1');
  return {
    title: document.title,
    visibleElements: visible,
    headings: [...document.querySelectorAll('h1,h2,h3,h4,h5,h6')].map((h) => h.tagName.toLowerCase()),
    h1: h1 ? { text: h1.textContent.trim().slice(0, 120), fontSize: getComputedStyle(h1).fontSize, top: Math.round(h1.getBoundingClientRect().top) } : null,
    families: top(families),
    fontSizes: top(sizes),
    textColors: top(colors),
    backgrounds: top(backgrounds),
    radii: top(radii),
    shadows: top(shadows).slice(0, 8),
  };
}

const runtime = await ensureRuntime();
const browser = await launchChromium(runtime);
fs.mkdirSync(args.out, { recursive: true });
const written = [];
let censusData = null;
try {
  for (const viewport of viewports) {
    const { context, page } = await openPage(browser, { viewport, url });
    const file = path.join(args.out, `${viewport.width}x${viewport.height}.png`);
    await page.screenshot({ path: file, fullPage: true });
    written.push(file);
    if (!args.noCensus && !censusData) censusData = await page.evaluate(census);
    await context.close();
  }
} catch (error) {
  await browser.close().catch(() => {});
  cleanup();
  die(EXIT.RUNTIME, `capture failed: ${error.message}`);
}
await browser.close();
cleanup();

if (censusData) {
  censusData.target = args.target;
  censusData.viewports = viewports;
  writeJson(path.join(args.out, 'census.json'), censusData);
  written.push(path.join(args.out, 'census.json'));
}
for (const f of written) process.stdout.write(`${f}\n`);
process.exit(EXIT.OK);
