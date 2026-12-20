#!/usr/bin/env node
// Mockup harness (plan 001 phase 8): screenshots the fixture phase — "Plans in
// specs" (task 7012), phase 13 "Перенесення планів у specs/" — one per tab, at
// 1440×900 dark theme, and prints the mockup screenshot each should be held
// next to for a side-by-side comparison.
//
// Starts nothing itself: run `VITE_MOCK=1 npx vite --port 5173` in another
// terminal first.
//
// Usage (from tools/swarmery/web):
//   node scripts/phase-page-shots.mjs            # all five tabs
//   node scripts/phase-page-shots.mjs --tab overview

import { chromium } from 'playwright-core';
import { mkdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const base = process.env.BASE_URL ?? 'http://localhost:5173';
const outDir = join(here, '..', '.shots');
mkdirSync(outDir, { recursive: true });

const PLAN_SLUG = 'swarmery';
const PLAN_EXTERNAL_ID = '2026-12-10-plans-in-specs';
const PHASE_SEQ = 13;

// App tab id → mockup file's tab id (phase-page.html?tab=…, tab-<id>.png).
const MOCKUP_TAB = {
  overview: 'overview',
  criteria: 'crit',
  runs: 'runs',
  forecast: 'forecast',
  doc: 'doc',
};
const APP_TABS = Object.keys(MOCKUP_TAB);

const mockupDir = resolve(here, '..', '..', '..', '..', 'specs', '001-phase-page-redesign', 'mockup');

function pathFor(tab) {
  const p = `/p/${PLAN_SLUG}/plans/${PLAN_EXTERNAL_ID}/phase/${String(PHASE_SEQ)}`;
  return tab === 'overview' ? p : `${p}/${tab}`;
}

const requested = process.argv.includes('--tab')
  ? [process.argv[process.argv.indexOf('--tab') + 1]]
  : APP_TABS;

for (const tab of requested) {
  if (!APP_TABS.includes(tab)) {
    console.error(`phase-page-shots: unknown tab "${tab}" — one of ${APP_TABS.join(', ')}`);
    process.exit(1);
  }
}

// CHROME_PATH points at a local Chromium where no Chrome channel is installed
// (CI containers, cloud sandboxes).
const browser = await chromium.launch(
  process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH, headless: true } : { channel: 'chrome', headless: true },
);
// The header opens folded (an operator convenience the static mockup doesn't
// depict); unfold it up front so every shot holds the mockup's own state —
// the state sentence and the pipeline card visible.
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
await context.addInitScript(() => {
  window.localStorage.setItem('swarmery.phaseHeaderCollapsed', '0');
  // The mockup is dark and Ukrainian, with the page alone on the screen: match
  // all three so a side-by-side shows layout differences, not settings.
  window.localStorage.setItem('swarmery.theme', JSON.stringify({ mode: 'dark' }));
  window.localStorage.setItem('swarmery.locale', 'uk');
  window.localStorage.setItem('swarmery.v4.panels', JSON.stringify({ nav: true, list: true, rail: true }));
});
const page = await context.newPage();

for (const tab of requested) {
  const path = pathFor(tab);
  await page.goto(base + path);
  await page.waitForLoadState('networkidle');
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(400); // mock latency + transitions
  // The page body scrolls inside the shell's own panel, so a full-page shot
  // stops at the viewport: grow the viewport to the tallest scroll panel.
  const tall = await page.evaluate(() => {
    let extra = 0;
    for (const el of document.querySelectorAll('*')) {
      const over = el.scrollHeight - el.clientHeight;
      const style = getComputedStyle(el);
      if (over > extra && /(auto|scroll)/.test(style.overflowY)) extra = over;
    }
    return extra;
  });
  await page.setViewportSize({ width: 1440, height: 900 + tall });
  await page.waitForTimeout(200);
  const shotPath = join(outDir, `phase-${tab}.png`);
  await page.screenshot({ path: shotPath, fullPage: true });
  const mockupShot = join(mockupDir, `tab-${MOCKUP_TAB[tab]}.png`);
  console.log(`✓ ${shotPath}`);
  console.log(`  compare against: ${mockupShot}`);
  await page.setViewportSize({ width: 1440, height: 900 });
}

await browser.close();
