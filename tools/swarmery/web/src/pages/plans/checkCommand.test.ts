// checkCommand (plan 102, SC-6): the text a [MANUAL] command's copy button puts
// on the clipboard — a subshell that enters the prepared checkout first, so it
// runs there from whatever directory the operator's terminal is in.

import { describe, expect, it } from 'vitest';
import { checkCommand } from './checkCommand';

const CHECKOUT = { path: '/wt/swarmery/check-12', repoRoot: '/Volumes/Work/swarmery' };

describe('checkCommand (SC-6)', () => {
  it('wraps a plain command in a subshell that enters the checkout', () => {
    expect(checkCommand('npm test', CHECKOUT)).toBe("(cd '/wt/swarmery/check-12' && npm test)");
  });

  it('keeps a path with a space whole by single-quoting it', () => {
    expect(checkCommand('make build', { ...CHECKOUT, path: '/wt/my repo/check-12' })).toBe(
      "(cd '/wt/my repo/check-12' && make build)",
    );
  });

  it("escapes a quote inside the path as '\\''", () => {
    expect(checkCommand('go test ./...', { ...CHECKOUT, path: "/wt/bob's/check-12" })).toBe(
      "(cd '/wt/bob'\\''s/check-12' && go test ./...)",
    );
  });

  it('replaces the repository root, as a whole path prefix, with the checkout path', () => {
    expect(
      checkCommand('bash /Volumes/Work/swarmery/scripts/x.sh /Volumes/Work/swarmery', CHECKOUT),
    ).toBe("(cd '/wt/swarmery/check-12' && bash /wt/swarmery/check-12/scripts/x.sh /wt/swarmery/check-12)");
    // a longer sibling directory is not the repository root
    expect(checkCommand('ls /Volumes/Work/swarmery-workspace', CHECKOUT)).toBe(
      "(cd '/wt/swarmery/check-12' && ls /Volumes/Work/swarmery-workspace)",
    );
  });
});
