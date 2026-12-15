// The paths field of an allow-add-to-scope answer on a decision that named no
// file (run-friction phase 8): what to open, as paths or globs, each under one
// of the doc's protected globs. Rendered under the answer's DecisionCard in the
// phase's state block and on the Needs you card alike.

import { useLingui } from '@lingui/react/macro';
import type { PhaseDecisionAnswer } from './usePhaseDecisionAnswer';

export function AllowPathsField({ form }: { form: PhaseDecisionAnswer }): JSX.Element | null {
  const { t } = useLingui();
  if (!form.needsPaths) return null;
  return (
    <label className="mt-1.5 block font-mono text-[10.5px] text-ink-dim">
      {t`The stop named no file. Paths or globs to open (each under a protected glob):`}
      <input
        type="text"
        aria-label={t`paths to open`}
        value={form.paths}
        onChange={(e) => form.setPaths(e.target.value)}
        // i18n-ignore: an example glob, not prose
        placeholder="src/**/*.go"
        className="mt-1 block w-full rounded border border-line bg-transparent px-2 py-1 font-mono text-[11px] text-ink"
      />
    </label>
  );
}
