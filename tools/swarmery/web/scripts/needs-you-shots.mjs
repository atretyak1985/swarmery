#!/usr/bin/env node
// Mockup harness (plan 097 phase 1): screenshots "Потребує вас" in mock mode —
// one per mockup state — at 1440×940 dark, and prints the mockup screenshot
// each should be held next to for a side-by-side comparison.
//
// Starts nothing itself: run `VITE_MOCK=1 npx vite --port 5173` in another
// terminal first.
//
// Usage (from tools/swarmery/web):
//   node scripts/needs-you-shots.mjs

import { chromium } from 'playwright-core';
import { mkdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const base = process.env.BASE_URL ?? 'http://localhost:5173';
const outDir = join(here, '..', '.shots');
mkdirSync(outDir, { recursive: true });

const mockupDir = resolve(here, '..', '..', '..', '..', 'specs', '097-needs-you-redesign', 'mockup');

// sessionName (data-name on the list row) of each fixture item (src/mock/data.ts).
const DECISION_ROW = 'Phase page redesign · Phase 4: Runs tab';
const MERGE_ROW = 'sdd-repo-specs · Phase 12: Review follow-ups';
const QUESTION_ROW = 'Автопілот: автозакриття питань рев’ю';

async function settle(page) {
  await page.waitForLoadState('networkidle');
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(400); // mock latency + transitions
}

async function selectRow(page, name) {
  await page.locator(`[data-testid="needs-you-row"][data-name="${name}"] button`).first().click();
  await page.waitForTimeout(150);
}

async function shoot(page, name, mockupFile) {
  const shotPath = join(outDir, `needs-you-${name}.png`);
  await page.screenshot({ path: shotPath });
  const mockupShot = join(mockupDir, mockupFile);
  console.log(`✓ ${shotPath}`);
  console.log(`  compare against: ${mockupShot}`);
}

// CHROME_PATH points at a Chromium binary where no Chrome channel is installed
// (a CI box, a cloud container); the default stays the installed Chrome.
const launch = process.env.CHROME_PATH
  ? { executablePath: process.env.CHROME_PATH, headless: true, args: ['--no-sandbox'] }
  : { channel: 'chrome', headless: true };
const browser = await chromium.launch(launch);
const page = await browser.newPage({ viewport: { width: 1440, height: 940 }, colorScheme: 'dark' });
// The mockup is in Ukrainian: render the app in the same locale (SHOTS_LOCALE=en
// for the English UI), so a side-by-side compares layout, not language.
const locale = process.env.SHOTS_LOCALE ?? 'uk';
await page.addInitScript((l) => window.localStorage.setItem('swarmery.locale', l), locale);

await page.goto(`${base}/needs-you`);
await settle(page);

await selectRow(page, DECISION_ROW);
await shoot(page, 'decision', 'decision.png');

// The decision's third option — "my own answer" — needs its own screenshot
// (decision-own-answer.png): the mockup shows the textarea it opens.
await page.getByRole('radio', { name: /own answer|власна відповідь/i }).first().click({ force: true });
await page.waitForTimeout(150);
await shoot(page, 'decision-own-answer', 'decision-own-answer.png');

await selectRow(page, MERGE_ROW);
await shoot(page, 'merge', 'merge.png');

await selectRow(page, QUESTION_ROW);
await shoot(page, 'question', 'question.png');

// "Can wait" is closed by default (plan 097 phase 2): open its toggle with the
// decision still selected — the mockup's can-wait-open.png keeps the decision
// card in the detail pane and shows the opened section in the list.
const waitToggle = page.getByRole('button', { name: /Can wait|Можуть зачекати/ });
if (await waitToggle.count() > 0) {
  await waitToggle.first().click();
  await page.waitForTimeout(150);
}
await selectRow(page, DECISION_ROW);
await shoot(page, 'can-wait-open', 'can-wait-open.png');

await browser.close();
