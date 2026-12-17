// The staged planning wizard's plan files, for the same Files view the plan
// page uses (PlanFilesView): the plan dir the project's wizard session is
// writing, read through /api/projects/{id}/planning/{files,doc} and written —
// only at a review stop — through PUT …/planning/doc.
//
// Also the stage vocabulary the review stop and the running panel share: the
// operator-facing names, and which files each stage writes.

import { msg } from '@lingui/core/macro';
import type { MessageDescriptor } from '@lingui/core';
import { fetchPlanningDoc, fetchPlanningFiles, savePlanningDoc } from '../../api';
import type { PlanningStage } from '../../api/types';
import type { PlanFileEntry, PlanFilesSource } from '../plans/files/planFilesSource';

export function wizardFilesSource(projectId: number): PlanFilesSource {
  return {
    key: `wizard:${String(projectId)}`,
    list: () => fetchPlanningFiles(projectId),
    read: (path) => fetchPlanningDoc(projectId, path),
    save: (path, content) => savePlanningDoc(projectId, path, content),
  };
}

export type WizardStage = Exclude<PlanningStage, ''>;

export const WIZARD_STAGES: readonly WizardStage[] = ['spec', 'plan', 'phases'];

/** The stage's name on screen; code and URLs keep spec / plan / phases. */
export const STAGE_LABEL: Record<WizardStage, MessageDescriptor> = {
  spec: msg`Specification`,
  plan: msg`Technical plan`,
  phases: msg`Phases`,
};

export function isWizardStage(v: string | undefined | null): v is WizardStage {
  return v === 'spec' || v === 'plan' || v === 'phases';
}

/** 1-based position of the stage (1…3). */
export function stageNumber(stage: WizardStage): number {
  return WIZARD_STAGES.indexOf(stage) + 1;
}

/** Whether `path` (plan-relative) is one of the files `stage` writes. */
export function isStageFile(stage: WizardStage, path: string): boolean {
  switch (stage) {
    case 'spec':
      return path === 'research.md' || path === 'spec.md' || path.startsWith('checklists/');
    case 'plan':
      return (
        path === 'README.md' || path === 'data-model.md' || path === 'quickstart.md' || path.startsWith('contracts/')
      );
    case 'phases':
      return /^phase-\d+-[^/]*\.md$/.test(path) || path === 'manifest.json';
  }
}

/** The file a stop opens first: spec.md, README.md, or the lowest phase doc. */
export function stageDefaultFile(stage: WizardStage, files: readonly PlanFileEntry[]): string | null {
  const has = (p: string): boolean => files.some((f) => f.type === 'file' && f.path === p);
  if (stage === 'spec') return has('spec.md') ? 'spec.md' : null;
  if (stage === 'plan') return has('README.md') ? 'README.md' : null;
  const phases = files
    .filter((f) => f.type === 'file' && /^phase-\d+-[^/]*\.md$/.test(f.path))
    .map((f) => ({ path: f.path, n: Number(/^phase-(\d+)-/.exec(f.path)?.[1] ?? 0) }))
    .sort((a, b) => a.n - b.n || a.path.localeCompare(b.path));
  return phases[0]?.path ?? null;
}
