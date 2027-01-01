// What a plan reads as, from the Epic the daemon sends: phase status against the
// completion gate, and the numbers the list row and the plan header show. Pure, so
// the two can never disagree, and nothing here invents a field: the spend is the
// sum of the sessions linked to the plan, because the API carries no cost per phase
// and no forecast in dollars (plan D-5); the goal is a sentence of the README,
// because the API carries no goal at all.

import { plural, t } from '@lingui/core/macro';
import type { BoardColumn, Epic, EpicPhase } from '../../api/types';
import type { GlyphState } from '../../components/place/StateGlyph';
import type { PhaseTab } from './PhasePanel';

/** A board column that counts as "resolved" for the dependency gate. */
function isResolvedColumn(col: BoardColumn | null): boolean {
  return col === 'done' || col === 'archived';
}

export type PhaseStatus = 'pending' | 'in_progress' | 'done' | 'unverified' | 'unreported' | 'blocked';

/** Derives a phase's display status from checkbox progress, a live run, and the
 * dependency gate. The result stays a coarse LIFECYCLE state — whether a process
 * is attached to it is resolved by `phaseChip` at the call site. */
export function phaseStatus(p: EpicPhase, resolvedSeqs: Set<number>): PhaseStatus {
  // An activated phase whose board task is resolved is done regardless of
  // checkbox progress — the board is the source of truth once dispatched.
  if (isResolvedColumn(p.boardColumn)) return 'done';
  // THE completion gate, computed by the daemon (internal/phasegate) — not a
  // client-side `done === total`, which is how this file used to answer and how it
  // came to disagree with the daemon about the same row. `unverified` means the
  // criteria are all ticked and the verification the doc asked for never landed.
  if (p.completionState === 'complete') return 'done';
  if (p.completionState === 'unverified') return 'unverified';
  if (p.completionState === 'unreported') return 'unreported';
  // The doc's own `Status: In progress` marker wins over the dependency gate —
  // an executor writing it is literally working on the phase right now.
  // (`done` must be earned by ticking every checkbox; a `done` marker alone is ignored.)
  if (p.docStatus === 'in_progress') return 'in_progress';
  // A run in flight is the strongest statement that can be made about a phase —
  // stronger than a dependency gate computed from checkboxes the run is in the
  // middle of ticking. Without this a phase whose dependency sits at 11/12
  // renders `blocked` while its executor is demonstrably working.
  if (p.runState === 'running') return 'in_progress';
  if (p.dependsOn.some((seq) => !resolvedSeqs.has(seq))) return 'blocked';
  if (p.checkboxesDone > 0 || p.boardColumn === 'in_progress' || p.boardColumn === 'in_review')
    return 'in_progress';
  return 'pending';
}

/** Which seq numbers are "resolved" — their board task is done/archived OR the
 * daemon's completion gate calls them complete. Renders depends-on badges and
 * feeds the phase-status derivation.
 *
 * The gate, never a local derivation: a process that exited 0 having ticked
 * nothing is not a completed phase, and neither is one whose criteria are all
 * ticked while the verification it asked for never landed. Re-deriving either
 * rule here is what let the client offer a Run button the daemon then refuses. */
export function computeResolvedSeqs(phases: EpicPhase[]): Set<number> {
  const s = new Set<number>();
  for (const p of phases) {
    // `completionState`, never a local checkbox comparison: the daemon's dependency
    // gate refuses a fully-ticked phase whose verification never landed, and a
    // client that marked it resolved would offer a Run button the daemon then
    // rejects. One gate, one answer.
    if (isResolvedColumn(p.boardColumn) || p.completionState === 'complete') s.add(p.seq);
  }
  return s;
}

/** A plan is complete when every phase reads done — the gate for the plan
 * rail's Summary tab. */
export function planComplete(epic: Epic, resolvedSeqs: Set<number>): boolean {
  return epic.phases.length > 0 && epic.phases.every((p) => phaseStatus(p, resolvedSeqs) === 'done');
}

/** Whether anything of the plan is live: the whole-plan run, a phase's run or a
 * phase's verification (the daemon's planWorking). */
export function planWorking(epic: Epic): boolean {
  return (
    epic.planRun?.runState === 'running' ||
    epic.phases.some((p) => p.runState === 'running' || p.verifyRunning === true)
  );
}

/** A whole-plan run that ended `failed` still says something only while the
 * plan is unfinished. Once every phase is done — typically landed by per-phase
 * runs after the plan run was cancelled — the failure is history, and showing
 * it as the plan's state misreads a finished plan as a broken one. */
export function planRunFailed(epic: Epic, resolvedSeqs: Set<number>): boolean {
  return epic.planRun?.runState === 'failed' && !planComplete(epic, resolvedSeqs);
}

/** Blocked on the operator: a decision holds it, or every open criterion is one
 * only a person closes. `[LAND]` criteria are closed by landing, so they do not
 * keep a manual phase off this list. */
export function phaseNeedsYou(p: EpicPhase): boolean {
  if (p.decisionHold != null || p.guardDecision != null || p.reviewDecision != null) return true;
  const open = p.checkboxesTotal - p.checkboxesDone;
  return p.manualOpen > 0 && p.manualOpen + p.landOpen >= open;
}

/** The phase tab where what holds the phase is answered. Decisions and landing
 *  steps live in the state block that heads every tab, so they open on
 *  Overview; a phase only hand checks keep open opens on Criteria, where they
 *  are ticked. */
export function phaseAnswerTab(p: EpicPhase): PhaseTab {
  if (p.guardDecision != null || p.reviewDecision != null || p.decisionHold != null) return 'overview';
  return phaseNeedsYou(p) ? 'criteria' : 'overview';
}

export function needYouCount(epic: Epic): number {
  return epic.phases.filter(phaseNeedsYou).length;
}

/** A phase on the plan's bar. `started` is what the design has no word for: a phase
 * with progress but no process, which is neither `running` nor `not started`. */
export type SegmentState =
  | 'landed'
  | 'running'
  | 'guard'
  | 'decision'
  | 'failed'
  | 'manual'
  | 'blocked'
  | 'started'
  | 'pending';

/** In the order of the ledger's glyph (phaseGlyph), so the bar never disagrees with
 * the row under it. A phase waiting on you outranks a run: that it runs is not what
 * the operator has to know about it. */
export function segmentState(p: EpicPhase, resolvedSeqs: Set<number>): SegmentState {
  if (phaseNeedsYou(p)) {
    if (p.guardDecision != null) return 'guard';
    return p.decisionHold != null || p.reviewDecision != null ? 'decision' : 'manual';
  }
  // executorState: a whole-plan run never stamps the phase's own run fields, so
  // the phase it is on is known only from the doc marker the daemon reads for it.
  if (p.runState === 'running' || p.verifyRunning === true || p.executorState === 'running') return 'running';
  const status = phaseStatus(p, resolvedSeqs);
  if (status === 'done') return 'landed';
  if (p.runState === 'failed' || p.runOutcome === 'failed') return 'failed';
  if (p.runState === 'blocked' || p.executorState === 'blocked') return 'blocked';
  return status === 'pending' || status === 'blocked' ? 'pending' : 'started';
}

const SEGMENT_ORDER: readonly SegmentState[] = [
  'landed',
  'running',
  'guard',
  'decision',
  'failed',
  'manual',
  'blocked',
  'started',
  'pending',
];

export interface LegendEntry {
  state: SegmentState;
  count: number;
}

/** How many phases stand in each state, leaving out the states nobody is in. */
export function planLegend(states: readonly SegmentState[]): LegendEntry[] {
  return SEGMENT_ORDER.flatMap((state) => {
    const count = states.filter((s) => s === state).length;
    return count === 0 ? [] : [{ state, count }];
  });
}

/** The state in one word or two, for a single phase. */
export function segmentWord(state: SegmentState): string {
  switch (state) {
    case 'landed':
      return t`landed`;
    case 'running':
      return t`running`;
    case 'guard':
      return t`guard stop`;
    case 'decision':
      return t`decision`;
    case 'failed':
      return t`failed`;
    case 'manual':
      return t`manual check`;
    case 'blocked':
      return t`blocked`;
    case 'started':
      return t`in progress`;
    case 'pending':
      return t`not started`;
  }
}

/** How many phases are in a state, for the legend and the blocker banner. */
export function segmentLabel(state: SegmentState, count: number): string {
  switch (state) {
    case 'landed':
      return t`${count} landed`;
    case 'running':
      return t`${count} running`;
    case 'failed':
      return t`${count} failed`;
    case 'blocked':
      return t`${count} blocked`;
    case 'guard':
      return plural(count, { one: '# guard stop', few: '# guard stops', many: '# guard stops', other: '# guard stops' });
    case 'decision':
      return plural(count, { one: '# decision', few: '# decisions', many: '# decisions', other: '# decisions' });
    case 'manual':
      return plural(count, {
        one: '# manual check',
        few: '# manual checks',
        many: '# manual checks',
        other: '# manual checks',
      });
    case 'started':
      return t`${count} in progress`;
    case 'pending':
      return t`${count} not started`;
  }
}

/** The grey half of the blocker banner: what the waiting phases wait for. */
export function blockerDetail(legend: readonly LegendEntry[]): string {
  return legend
    .filter((e) => e.state === 'guard' || e.state === 'decision' || e.state === 'manual')
    .map((e) => segmentLabel(e.state, e.count))
    .join(', ');
}

export function phasesLanded(epic: Epic, resolvedSeqs: Set<number>): number {
  return epic.phases.filter((p) => phaseStatus(p, resolvedSeqs) === 'done').length;
}

/** What the plan's sessions cost, or null while none of them is priced: an unknown
 * spend is not $0. */
export function planSpent(epic: Epic): number | null {
  const priced = epic.linkedSessions.flatMap((s) => (s.costUsd === null ? [] : [s.costUsd]));
  return priced.length === 0 ? null : priced.reduce((sum, c) => sum + c, 0);
}

/** Whole dollars, as the design has them, and cents only below a dollar. */
export function fmtSpent(usd: number): string {
  return usd < 1 ? `$${usd.toFixed(2)}` : `$${Math.round(usd).toString()}`;
}

/** The latest sign of life on the plan: a phase doc written, or a run started. */
export function planUpdatedAt(epic: Epic): string | null {
  const stamps = epic.phases.flatMap((p) => [p.docUpdatedAt, p.runStartedAt]);
  stamps.push(epic.startedAt);
  let latest: string | null = null;
  let latestMs = Number.NEGATIVE_INFINITY;
  for (const iso of stamps) {
    if (iso === null) continue;
    const ms = new Date(iso).getTime();
    if (ms > latestMs) {
      latest = iso;
      latestMs = ms;
    }
  }
  return latest;
}

/** A plan has no branch of its own: this is the branch its latest phase run
 * committed on, and null for a plan that never ran. */
export function planBranch(epic: Epic): string | null {
  let branch: string | null = null;
  let latestMs = Number.NEGATIVE_INFINITY;
  for (const p of epic.phases) {
    if (p.runBranch === '') continue;
    const ms = p.runStartedAt === null ? 0 : new Date(p.runStartedAt).getTime();
    if (ms >= latestMs) {
      branch = p.runBranch;
      latestMs = ms;
    }
  }
  return branch;
}

/** The plan's glyph in the list. What blocks outranks what runs; a finished or
 * parked plan blocks nothing, whatever its phases still hold. */
export type PlanGlyph = Extract<GlyphState, 'needs' | 'working' | 'failed' | 'stopped' | 'done' | 'pending'>;

export function planGlyph(epic: Epic, resolvedSeqs: Set<number>): PlanGlyph {
  const complete = planComplete(epic, resolvedSeqs);
  if (epic.status === 'archived') return complete ? 'done' : 'stopped';
  if (needYouCount(epic) > 0) return 'needs';
  if (epic.planRun?.runState === 'running' || epic.phases.some((p) => p.runState === 'running')) return 'working';
  if (epic.planRun?.runState === 'failed' && !complete) return 'failed';
  if (epic.status === 'paused') return 'stopped';
  return complete ? 'done' : 'pending';
}

/** `phase 13 running`, or how many are. */
function runningWord(epic: Epic): string {
  const running = epic.phases.filter((p) => p.runState === 'running');
  const seq = String(running[0]?.seq ?? '');
  return plural(running.length, {
    one: `phase ${seq} running`,
    few: '# phases running',
    many: '# phases running',
    other: '# phases running',
  });
}

export interface PlanStateLine {
  glyph: PlanGlyph;
  /** The bold words, in the state's colour; '' when the rest says it all. */
  lead: string;
  rest: string;
}

/** The header's one sentence: `Phase 13 running · 2 of 4 landed · $2`. */
export function planStateLine(epic: Epic, resolvedSeqs: Set<number>): PlanStateLine {
  const glyph = planGlyph(epic, resolvedSeqs);
  const landed = String(phasesLanded(epic, resolvedSeqs));
  const total = String(epic.phases.length);
  const spent = planSpent(epic);
  const rest = [t`${landed} of ${total} landed`, ...(spent === null ? [] : [fmtSpent(spent)])].join(' · ');
  return { glyph, lead: planLead(epic, glyph), rest };
}

function planLead(epic: Epic, glyph: PlanGlyph): string {
  switch (glyph) {
    case 'needs':
      return t`Waits on you`;
    case 'working': {
      const running = epic.phases.filter((p) => p.runState === 'running');
      const seq = String(running[0]?.seq ?? '');
      if (running.length === 0) return t`Plan run in progress`;
      return plural(running.length, {
        one: `Phase ${seq} running`,
        few: '# phases running at once',
        many: '# phases running at once',
        other: '# phases running at once',
      });
    }
    case 'failed':
      return t`The plan run failed`;
    case 'stopped':
      return epic.status === 'archived' ? t`Archived` : t`Paused`;
    case 'done':
      return t`All landed`;
    case 'pending':
      return epic.rollup.done === 0 ? t`Not started` : '';
  }
}

/** The list row's one sentence: `3 of 7 landed · 2 need you`. */
export function planSummary(epic: Epic, resolvedSeqs: Set<number>): string {
  const landed = String(phasesLanded(epic, resolvedSeqs));
  const total = String(epic.phases.length);
  const needs = needYouCount(epic);
  const parts = [
    t`${landed} of ${total} landed`,
  ];
  if (needs > 0) {
    parts.push(plural(needs, { one: '# needs you', few: '# need you', many: '# need you', other: '# need you' }));
  } else if (epic.phases.some((p) => p.runState === 'running')) {
    parts.push(runningWord(epic));
  } else if (epic.status === 'paused') {
    parts.push(t`paused`);
  } else if (planComplete(epic, resolvedSeqs)) {
    parts.push(t`all landed`);
  } else if (epic.rollup.done === 0) {
    parts.push(t`not started`);
  }
  return parts.join(' · ');
}

/** The body of one `## <heading>` markdown section (up to the next `## `
 * heading), or null when the doc has no such section / it is empty. */
export function extractSection(md: string, heading: string): string | null {
  const lines = md.split('\n');
  const want = `## ${heading}`.toLowerCase();
  const start = lines.findIndex((l) => l.trim().toLowerCase() === want);
  if (start === -1) return null;
  const body: string[] = [];
  for (const line of lines.slice(start + 1)) {
    if (/^##\s/.test(line)) break;
    body.push(line);
  }
  const text = body.join('\n').trim();
  return text === '' ? null : text;
}

/** What a phase doc says the phase is for; null when it says nothing. */
export function phaseGoal(doc: string): string | null {
  // i18n-ignore — headings matched in the doc, never shown
  return extractSection(doc, 'Goal') ?? extractSection(doc, 'Objective');
}

/** Sections a plan README states its aim in, plain words first. */
// i18n-ignore — headings matched in the doc, never shown
const GOAL_SECTIONS = ['In plain words', 'Objective', 'Goal'];

/** The plan's goal as one sentence: the first sentence of the README's first aim
 * section that opens with prose, or null when none does. */
export function planGoal(readme: string): string | null {
  for (const heading of GOAL_SECTIONS) {
    const body = extractSection(readme, heading);
    if (body === null) continue;
    const paragraph = (body.split(/\n\s*\n/)[0] ?? '').replace(/\s+/g, ' ').replace(/[*`]/g, '').trim();
    if (paragraph === '' || /^[|#>-]/.test(paragraph)) continue;
    // A stop counts only before a capital, so `e.g. this` does not end the goal.
    return /^.*?[.!?…](?=\s+[\p{Lu}]|$)/u.exec(paragraph)?.[0] ?? paragraph;
  }
  return null;
}
