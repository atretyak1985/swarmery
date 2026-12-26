// Under a criterion ticked while the run's review and verification still hold
// the phase doc: the daemon keeps the tick and writes it once they end.

import { Trans } from '@lingui/react/macro';

export function DeferredTickNote(): JSX.Element {
  return (
    <div role="status" className="mt-0.5 font-mono text-[10.5px] text-blue">
      <Trans>
        Accepted — it is saved once the review and verification end. If they send the work back, check again.
      </Trans>
    </div>
  );
}
