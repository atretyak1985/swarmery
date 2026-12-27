// The way out of "this plan is under review": one button that merges the plan's
// PR. It stands in the plan header where "Run plan" will be, and in the strip of
// a run refused because the plan is not in the default branch yet. The daemon
// checks the PR (CI, draft, unpushed edits) and the error it answers is shown
// beside the button, which then retries.

import { useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { mergePlanPR } from '../../api';
import { BTN_MAIN } from '../../components/place/buttons';

export function MergePlanPR({ taskId, onMerged }: { taskId: number; onMerged?: (() => void) | undefined }): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const merge = (): void => {
    setBusy(true);
    setFailed(null);
    mergePlanPR(taskId)
      .then(() => onMerged?.())
      .catch((e: unknown) => setFailed(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <button
        type="button"
        disabled={busy}
        onClick={merge}
        data-tip={t`merge the plan's PR into the default branch — its phases can run after that`}
        className={BTN_MAIN}
      >
        {busy ? t`Merging…` : t`Merge plan PR`}
      </button>
      {failed !== null && (
        <span role="alert" className="max-w-[60ch] text-[12px] leading-[1.4] break-words text-red">
          {t`plan PR not merged: ${failed}`}
        </span>
      )}
    </span>
  );
}
