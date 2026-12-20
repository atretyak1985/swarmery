// The needs-you mock fixtures (plan 097 phase 1): the five groups the mockup
// (specs/097-needs-you-redesign/mockup/needs-you.html) shows — a phase decision,
// a landing-only phase, an autopilot question, six recurring-tool-error advisor
// findings and 200 verdicts the agent already handled.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/mock/needsYou.test.ts`.

import { describe, expect, it } from 'vitest';
import { MOCK_VERDICTS } from '../api/triage';
import { mockApi } from './data';

describe('needs-you mock fixtures', () => {
  it('serves a blocking decision, a landing-only phase and a question', async () => {
    const { items } = await mockApi.needsYou();
    expect(items).toHaveLength(3);

    const decision = items.find((i) => i.kind === 'phase' && i.state?.blocker.code === 'decision-open');
    expect(decision).toBeDefined();
    expect(decision?.phase?.planTitle).toBe('Phase page redesign');
    expect(decision?.phase?.seq).toBe(4);
    expect(decision?.state?.blocker.params?.decisionId).toBe('D-7');
    expect(decision?.state?.next?.options).toHaveLength(2);
    // ~24 min blocking, within a few seconds of the fixture's own clock.
    expect(decision?.blockingSeconds).toBeGreaterThanOrEqual(24 * 60 - 5);
    expect(decision?.blockingSeconds).toBeLessThanOrEqual(24 * 60 + 5);

    const landing = items.find((i) => i.kind === 'phase' && i.state?.blocker.code !== 'decision-open');
    expect(landing).toBeDefined();
    expect(landing?.phase?.planTitle).toBe('sdd-repo-specs');
    expect(landing?.phase?.seq).toBe(12);
    expect(landing?.state?.blocker.code).toBe('not-pushed');

    const question = items.find((i) => i.kind === 'question');
    expect(question).toBeDefined();
    expect(question?.sessionName).toBe('Автопілот: автозакриття питань рев’ю');
  });

  it('serves six recurring-tool-error advisor findings with the mockup counts', async () => {
    const { recommendations } = await mockApi.retroRecommendations();
    const errorGroups = recommendations.filter((r) => r.rule === 'T1' && r.target_kind === 'error_group');
    expect(errorGroups).toHaveLength(6);
    const counts = errorGroups.map((r) => (r.evidence as { count: number }).count);
    expect(counts).toEqual([71, 52, 38, 24, 17, 12]);
  });

  it('serves 200 verdicts the agent already handled, all within the last 7 days', () => {
    const since = Date.now() - 7 * 24 * 3600 * 1000;
    const handled = MOCK_VERDICTS.filter((v) => v.state === 'applied' && Date.parse(v.createdAt) >= since);
    expect(handled).toHaveLength(200);
  });
});
