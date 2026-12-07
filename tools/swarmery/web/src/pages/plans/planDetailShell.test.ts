// extractChecks must see the same criteria the daemon counts
// (internal/wsingest CountCheckboxes over mdfence.ForEachLine): a checkbox
// quoted inside a ``` or ~~~ fence is an example, not a criterion. Counting it
// here would make the Criteria list and the header disagree with the index.

import { describe, expect, it } from 'vitest';
import { extractChecks } from './planDetailShell';

describe('extractChecks', () => {
  it('reads ticked and open criteria with their 0-based source lines', () => {
    const md = ['## Acceptance Criteria', '- [x] Build passes.', '* [ ] Tests pass.'].join('\n');
    expect(extractChecks(md)).toEqual([
      { line: 1, done: true, text: 'Build passes.' },
      { line: 2, done: false, text: 'Tests pass.' },
    ]);
  });

  it('skips checkboxes inside backtick and tilde fences', () => {
    const md = [
      '- [x] real one',
      '```markdown',
      '- [ ] quoted example',
      '```',
      '~~~~',
      '- [ ] another example',
      '~~~ still inside: a shorter or different marker does not close it',
      '```',
      '~~~~',
      '- [ ] real two',
    ].join('\n');
    expect(extractChecks(md).map((c) => c.text)).toEqual(['real one', 'real two']);
  });

  it('treats an unclosed fence as hiding everything after it', () => {
    const md = ['- [ ] before', '```', '- [ ] after'].join('\n');
    expect(extractChecks(md).map((c) => c.text)).toEqual(['before']);
  });

  it('does not treat a marker indented four spaces as a fence', () => {
    const md = ['    ```', '- [ ] still counted'].join('\n');
    expect(extractChecks(md).map((c) => c.text)).toEqual(['still counted']);
  });
});
