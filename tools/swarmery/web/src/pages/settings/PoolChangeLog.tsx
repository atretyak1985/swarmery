// The pool settings change log (Settings → Resources): every write, reset and
// preset, newest first — the stored value before and after (an absent one is
// "unset"), the value in force before and after, and who made the change.

import { Trans, useLingui } from '@lingui/react/macro';
import type { PoolSettingChange } from '../../api/resourcePool';
import { fmtDateTime } from '../../lib/format';
import { BODY_ROW, Card, CardEmpty, HEAD_ROW, TABLE, TD, TH } from './PoolUsage';

export function PoolChangeLog({ changes }: { changes: PoolSettingChange[] }): JSX.Element {
  const { t } = useLingui();
  const stored = (v: string | null): string => v ?? t`unset`;
  return (
    <Card title={<Trans>change log</Trans>}>
      {changes.length === 0 ? (
        <CardEmpty>
          <Trans>no setting has been changed yet</Trans>
        </CardEmpty>
      ) : (
        <table className={TABLE}>
          <thead>
            <tr className={HEAD_ROW}>
              <th scope="col" className={TH}>
                {t`when`}
              </th>
              <th scope="col" className={TH}>
                {t`key`}
              </th>
              <th scope="col" className={TH}>
                {t`stored`}
              </th>
              <th scope="col" className={TH}>
                {t`in force`}
              </th>
              <th scope="col" className={TH}>
                {t`origin`}
              </th>
            </tr>
          </thead>
          <tbody>
            {changes.map((c) => (
              <tr key={c.id} className={BODY_ROW} data-testid="change">
                <td className={`${TD} text-ink-faint`}>{fmtDateTime(c.changedAt)}</td>
                <td className={TD}>{c.key}</td>
                <td className={TD}>
                  {stored(c.oldValue)} → {stored(c.newValue)}
                </td>
                <td className={TD}>
                  {c.oldEffective} → {c.newEffective}
                </td>
                <td className={TD}>{c.origin}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}
