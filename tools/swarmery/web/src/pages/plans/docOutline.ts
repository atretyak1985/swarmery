// The Document tab's left-hand table of contents (phase 6, SC-7): one entry
// per `## ` heading, with a short note — criteria done/total, a plain list's
// item count, or `порожньо` for an empty Completion Report — so the reader
// can tell what is in a section before opening it. splitSections() backs the
// tab's own body render: same heading/anchor split, with the section's body
// text instead of a note.

import { headingId } from '../../lib/headingId';

export interface OutlineEntry {
  heading: string;
  anchor: string;
  note: string;
}

export interface DocSection {
  heading: string;
  anchor: string;
  body: string;
}

/** Walks `md.split('\n')`, calling `onLine(raw)` for every line that is not
 * inside a fenced code block. Mirrors the fence rule in planDetailShell's
 * extractChecks (and internal/mdfence.ForEachLine): a line of 3+ backticks or
 * tildes (at most 3 spaces in) opens a fence; only the same character, at
 * least as long, closes it. Without this, a fenced example — the Copy-paste
 * Agent Prompt's own body quotes `## Completion Report` as prose — would be
 * read as real structure (the past bug this pins down: splitting on the
 * heading TEXT anywhere in the doc instead of a real heading LINE). */
function forEachUnfencedLine(md: string, onLine: (raw: string) => void): void {
  let fenceChar = '';
  let fenceLen = 0;
  md.split('\n').forEach((raw) => {
    const fence = /^ {0,3}(`{3,}|~{3,})/.exec(raw)?.[1];
    if (fence !== undefined) {
      if (fenceLen === 0) [fenceChar, fenceLen] = [fence[0] ?? '', fence.length];
      else if (fence[0] === fenceChar && fence.length >= fenceLen) [fenceChar, fenceLen] = ['', 0];
      return;
    }
    if (fenceLen > 0) return;
    onLine(raw);
  });
}

function countChecks(body: string): { done: number; total: number } {
  let done = 0;
  let total = 0;
  forEachUnfencedLine(body, (raw) => {
    const m = /^\s*[-*]\s+\[([ xX])\]\s+/.exec(raw);
    if (m === null) return;
    total += 1;
    if ((m[1] ?? '').toLowerCase() === 'x') done += 1;
  });
  return { done, total };
}

function countListItems(body: string): number {
  let count = 0;
  forEachUnfencedLine(body, (raw) => {
    if (/^\s*[-*]\s+\[[ xX]\]\s+/.test(raw)) return; // a checkbox, not a plain item
    if (/^\s*[-*]\s+\S/.test(raw)) count += 1;
  });
  return count;
}

function noteFor(heading: string, body: string): string {
  // i18n-ignore: a doc structure marker (the phase doc's own heading text), not prose.
  if (heading === 'Completion Report' && body.trim() === '') return 'порожньо';
  const checks = countChecks(body);
  if (checks.total > 0) return `${String(checks.done)}/${String(checks.total)}`;
  const items = countListItems(body);
  return items > 0 ? String(items) : '';
}

/** Splits a doc into its `## `-headed sections (fence-aware: a heading quoted
 * inside a fenced example never counts). `## ` only — the mockup's outline
 * tracks top-level sections, not every `###` subheading. */
export function splitSections(md: string): DocSection[] {
  const lines = md.split('\n');
  const headings: { heading: string; anchor: string; start: number }[] = [];
  let fenceChar = '';
  let fenceLen = 0;
  lines.forEach((raw, i) => {
    const fence = /^ {0,3}(`{3,}|~{3,})/.exec(raw)?.[1];
    if (fence !== undefined) {
      if (fenceLen === 0) [fenceChar, fenceLen] = [fence[0] ?? '', fence.length];
      else if (fence[0] === fenceChar && fence.length >= fenceLen) [fenceChar, fenceLen] = ['', 0];
      return;
    }
    if (fenceLen > 0) return;
    const m = /^##\s+(.*)$/.exec(raw);
    if (m === null) return;
    const heading = (m[1] ?? '').trim();
    headings.push({ heading, anchor: headingId(heading), start: i });
  });

  return headings.map((h, idx) => {
    const end = headings[idx + 1]?.start ?? lines.length;
    const body = lines.slice(h.start + 1, end).join('\n');
    return { heading: h.heading, anchor: h.anchor, body };
  });
}

/** One entry per `## ` heading, each note empty unless its section holds
 * acceptance checkboxes, a plain list, or is the empty Completion Report
 * stub. */
export function outline(md: string): OutlineEntry[] {
  return splitSections(md).map((s) => ({
    heading: s.heading,
    anchor: s.anchor,
    note: noteFor(s.heading, s.body),
  }));
}
