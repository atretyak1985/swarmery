#!/usr/bin/env node
// SC-8 — CodeMirror stays out of the entry chunk.
//
// Reads dist/index.html after `npm run build`, collects the entry script and
// every <link rel="modulepreload"> chunk it names (what the browser fetches
// before the first paint), and fails (exit 1) when any of them contains
// "@codemirror" or "EditorView": the editor and its language packs must ride
// only in the lazy chunk that the Code place's file viewer imports.
//
// Prints the gzip size of those chunks together. No budget is enforced yet —
// the number is printed so a later change can set one.
//
// Usage (from tools/swarmery/web): node scripts/check-entry-chunk.mjs [distDir]

import { existsSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const here = dirname(fileURLToPath(import.meta.url));
const dist = resolve(process.argv[2] ?? join(here, '..', 'dist'));
const indexPath = join(dist, 'index.html');
const FORBIDDEN = ['@codemirror', 'EditorView'];

if (!existsSync(indexPath)) {
  console.error(`check-entry-chunk: ${indexPath} not found — run \`npm run build\` first`);
  process.exit(1);
}

const html = readFileSync(indexPath, 'utf8');

/** The value of `name` in one tag's attribute list, or undefined. */
function attr(tag, name) {
  const m = new RegExp(`\\s${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s>]+))`, 'i').exec(tag);
  return m === null ? undefined : (m[1] ?? m[2] ?? m[3]);
}

const chunks = new Set();
for (const tag of html.match(/<script\b[^>]*>/gi) ?? []) {
  const src = attr(tag, 'src');
  if (src !== undefined && attr(tag, 'type') === 'module') chunks.add(src);
}
for (const tag of html.match(/<link\b[^>]*>/gi) ?? []) {
  const href = attr(tag, 'href');
  if (href !== undefined && attr(tag, 'rel')?.toLowerCase() === 'modulepreload') chunks.add(href);
}

if (chunks.size === 0) {
  console.error('check-entry-chunk: no entry script found in dist/index.html');
  process.exit(1);
}

let failed = false;
let raw = 0;
let gz = 0;
for (const url of chunks) {
  // Vite writes root-absolute URLs (/assets/…); a base path prefix is not used here.
  const file = join(dist, url.replace(/^\.?\//, ''));
  if (!existsSync(file)) {
    console.error(`check-entry-chunk: ${url} is named in index.html but missing from ${dist}`);
    failed = true;
    continue;
  }
  const body = readFileSync(file);
  raw += body.length;
  gz += gzipSync(body).length;
  const text = body.toString('utf8');
  for (const needle of FORBIDDEN) {
    if (text.includes(needle)) {
      console.error(`check-entry-chunk: ${url} contains "${needle}" — CodeMirror leaked into the entry chunk`);
      failed = true;
    }
  }
}

const kb = (n) => `${(n / 1024).toFixed(1)} KB`;
console.log(`entry chunks: ${String(chunks.size)} · ${kb(raw)} raw · ${kb(gz)} gzip`);
for (const url of chunks) console.log(`  ${url}`);
if (failed) process.exit(1);
console.log('check-entry-chunk: ok — no CodeMirror in the entry chunks');
