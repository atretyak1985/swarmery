// docOutline (plan phase 6, SC-7): the Document tab's table of contents —
// one entry per `## ` heading, with a note that reports what the section
// holds without opening it.

import { describe, expect, it } from 'vitest';
import { outline } from './docOutline';

describe('outline', () => {
  it('lists one entry per `## ` heading, in order, with a slug anchor', () => {
    const md = ['# Phase 6', '', '## Goal', '', 'Rebuild the tab.', '', '## Risks', '', 'None.', ''].join('\n');
    expect(outline(md)).toEqual([
      { heading: 'Goal', anchor: 'goal', note: '' },
      { heading: 'Risks', anchor: 'risks', note: '' },
    ]);
  });

  it('notes a criteria section as done/total', () => {
    const md = [
      '## Acceptance Criteria',
      '',
      '- [x] First box ticked',
      '- [x] Second box ticked',
      '- [ ] Third box open',
      '',
    ].join('\n');
    expect(outline(md)).toEqual([{ heading: 'Acceptance Criteria', anchor: 'acceptance-criteria', note: '2/3' }]);
  });

  it('notes a plain list section by its item count', () => {
    const md = ['## Risks', '', '- Blast radius is one file.', '- A past bug this pins down.', ''].join('\n');
    expect(outline(md)).toEqual([{ heading: 'Risks', anchor: 'risks', note: '2' }]);
  });

  it('notes an empty Completion Report as порожньо', () => {
    const md = ['## Completion Report', '', '   ', ''].join('\n');
    expect(outline(md)).toEqual([{ heading: 'Completion Report', anchor: 'completion-report', note: 'порожньо' }]);
  });

  it('does not mistake a prompt line that mentions the heading text for the real section', () => {
    // The known past bug (doc Risks section): splitting on the FIRST occurrence
    // of the text "## Completion Report" instead of on the heading line itself
    // would make this doc's real, empty report look non-empty — the prompt's
    // own instructions (quoted inside a fence) contain that exact phrase.
    const md = [
      '## Copy-paste Agent Prompt',
      '',
      '```',
      'When every box is ticked, fill ## Completion Report with what shipped.',
      '```',
      '',
      '## Completion Report',
      '',
      '',
    ].join('\n');
    expect(outline(md)).toEqual([
      { heading: 'Copy-paste Agent Prompt', anchor: 'copy-paste-agent-prompt', note: '' },
      { heading: 'Completion Report', anchor: 'completion-report', note: 'порожньо' },
    ]);
  });

  it('ignores `###` and deeper subheadings', () => {
    const md = ['## Goal', '', '### Detail', '', 'text', ''].join('\n');
    expect(outline(md)).toEqual([{ heading: 'Goal', anchor: 'goal', note: '' }]);
  });
});
