// criteriaModel's pure split + evidence logic (plan phase-3-criteria-tab).

import { describe, expect, it } from 'vitest';
import type { Check } from './planDetailShell';
import { criterionEvidence, splitCriterion } from './criteriaModel';

describe('splitCriterion', () => {
  it('pulls the command and the SC tag out of a criterion that carries both', () => {
    const { command, tags } = splitCriterion(
      '`go test -count=1 ./internal/api/...` passes, covering `SC-15`',
    );
    expect(command).toBe('go test -count=1 ./internal/api/...');
    expect(tags).toEqual(['SC-15']);
  });

  it('recognises every command prefix the doc lists', () => {
    const prefixed = [
      '`go test ./...`',
      '`npm test`',
      '`npx vitest run`',
      '`bash scripts/x.sh`',
      '`make build`',
      '`grep -rn foo`',
      '`rg foo`',
      '`git status`',
      '`cd tools/swarmery`',
    ];
    for (const span of prefixed) {
      const inner = span.slice(1, -1);
      expect(splitCriterion(`do the thing: ${span}`).command).toBe(inner);
    }
  });

  it('leaves a non-command backtick span alone, in the prose, untouched', () => {
    const { command, prose, tags } = splitCriterion('`PhaseCriteriaTab.tsx` renders the new tab');
    expect(command).toBeNull();
    expect(tags).toEqual([]);
    expect(prose).toBe('`PhaseCriteriaTab.tsx` renders the new tab');
  });

  it('strips the command and tag spans from the prose, collapsing the gap', () => {
    const { prose } = splitCriterion('Run `npm test` and confirm `SC-4` passes');
    expect(prose).toBe('Run and confirm passes');
  });

  it('collects more than one SC tag', () => {
    const { tags } = splitCriterion('Covers `SC-1` and `SC-2`');
    expect(tags).toEqual(['SC-1', 'SC-2']);
  });

  it('only the FIRST command-looking span becomes the command; a later one stays prose', () => {
    const { command, prose } = splitCriterion('`npm test` then `make build`');
    expect(command).toBe('npm test');
    expect(prose).toBe('then `make build`');
  });

  it('a criterion with neither a command nor a tag keeps its prose whole', () => {
    const text = 'Toggling a criterion still writes the doc';
    expect(splitCriterion(text)).toMatchObject({ prose: text, command: null, tags: [] });
  });
});

describe('splitCriterion commands (SC-6)', () => {
  it('collects every command span of a criterion, in order, while command and prose stay as they were', () => {
    const { command, commands, prose } = splitCriterion('`npm test` then `make build`');
    expect(commands).toEqual(['npm test', 'make build']);
    expect(command).toBe('npm test');
    expect(prose).toBe('then `make build`');
  });

  it('reads a command that starts with NAME=value words before a known prefix', () => {
    const { command, commands } = splitCriterion('run `FOO=1 BAR=x go test ./...` and look');
    expect(command).toBe('FOO=1 BAR=x go test ./...');
    expect(commands).toEqual(['FOO=1 BAR=x go test ./...']);
  });

  it('accepts the wider prefix list', () => {
    for (const c of ['pnpm test', 'yarn build', 'cargo test', 'python3 x.py', 'swarmery version', 'sqlite3 db.sqlite']) {
      expect(splitCriterion(`do \`${c}\``).commands).toEqual([c]);
    }
  });

  it('a criterion without a command has no commands', () => {
    expect(splitCriterion('check the dashboard by hand').commands).toEqual([]);
  });
});

describe('criterionEvidence', () => {
  const NO_VERIFY = { verifyVerdict: null, verifyDetail: null };
  const check = (done: boolean): Check => ({ line: 0, text: 'x', done });

  it('a ticked criterion with no known run reads plainly', () => {
    expect(criterionEvidence(check(true), NO_VERIFY, { kind: 'auto' })).toBe('marked');
  });

  it('a ticked criterion with a known run names it', () => {
    expect(criterionEvidence(check(true), NO_VERIFY, { kind: 'auto', tickedInRun: 4 })).toBe('marked in run #4');
  });

  it('an open manual criterion says the operator marks it', () => {
    expect(criterionEvidence(check(false), NO_VERIFY, { kind: 'manual' })).toBe('you mark it');
  });

  it('an open land criterion says it closes on landing', () => {
    expect(criterionEvidence(check(false), NO_VERIFY, { kind: 'land' })).toBe('closes when it lands');
  });

  it('an open land criterion of a merged phase does not wait for a landing', () => {
    const phase = { ...NO_VERIFY, landing: { state: 'merged' as const } };
    expect(criterionEvidence(check(false), phase, { kind: 'land' })).toBe('merged, not ticked in the doc yet');
  });

  it('an open auto criterion with a verify verdict shows its detail\'s first line', () => {
    const phase = { verifyVerdict: 'fail' as const, verifyDetail: 'missing the fixture file\nstack trace…' };
    expect(criterionEvidence(check(false), phase, { kind: 'auto' })).toBe('missing the fixture file');
  });

  it('an open auto criterion with no verdict yet says so', () => {
    expect(criterionEvidence(check(false), NO_VERIFY, { kind: 'auto' })).toBe('the verifier has not run yet');
  });
});
