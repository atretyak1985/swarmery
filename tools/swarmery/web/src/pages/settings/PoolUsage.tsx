// The pool at one instant (Settings → Resources): how much of each resource is
// promised, really used and left; who holds what beside what that session
// actually uses; who runs outside the pool; and the last admissions turned away.
//
// Read-only — every number comes from GET /api/resource-pool. Nothing here is
// red: an over-reserved pool or a session above its budget is a state the pool
// recovers from on its own, so it is amber.

import { Trans, useLingui } from '@lingui/react/macro';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import type { PoolHolder, PoolRefusal, ResourcePoolStatus } from '../../api/resourcePool';
import { Empty } from '../../components/ui';
import { fmtAgo } from '../../lib/format';

/** At most this many refusals are listed. */
export const MAX_REFUSALS = 20;

/** "2048 MB (2.0 GB)": memory in MB with a GB hint from 1024 MB up. */
export function fmtMb(mb: number): string {
  if (mb < 1024) return `${String(mb)} MB`;
  return `${String(mb)} MB (${(mb / 1024).toFixed(1)} GB)`;
}

/** A card with an upper-case caption, the frame every block on this tab shares. */
export function Card({ title, children }: { title: ReactNode; children: ReactNode }): JSX.Element {
  return (
    <div className="overflow-hidden rounded-xl border border-line bg-surface">
      <div className="border-b border-line px-3 py-2 font-mono text-[10px] tracking-wide text-ink-faint uppercase">
        {title}
      </div>
      {children}
    </div>
  );
}

/** An empty state inside a card. */
export function CardEmpty({ children }: { children: ReactNode }): JSX.Element {
  return (
    <div className="px-3 py-1">
      <Empty>{children}</Empty>
    </div>
  );
}

export const TH = 'px-3 py-1.5 text-left font-normal text-ink-faint';
export const TD = 'px-3 py-1.5 align-top';
export const TABLE = 'w-full border-collapse font-mono text-[11px] text-ink';
export const HEAD_ROW = 'border-b border-line text-[10px] tracking-wide uppercase';
export const BODY_ROW = 'border-b border-line last:border-b-0';


function UsageTable({ pool }: { pool: ResourcePoolStatus }): JSX.Element {
  const { t } = useLingui();
  const off = <span className="text-ink-faint">{t`off`}</span>;
  const rows: { key: string; name: string; off: boolean; cells: ReactNode[] }[] = [
    {
      key: 'sessions',
      name: t`sessions`,
      off: false,
      cells: [pool.sessions.limit, pool.sessions.reserved, '—', pool.sessions.free],
    },
    {
      key: 'workers',
      name: t`workers`,
      off: pool.limits.workersOff,
      cells: [pool.workers.limit, pool.workers.reserved, pool.workers.used, pool.workers.free],
    },
    {
      key: 'memory',
      name: t`memory`,
      off: pool.limits.memOff,
      cells: [
        fmtMb(pool.memory.limit),
        fmtMb(pool.memory.reserved),
        fmtMb(pool.memory.used),
        fmtMb(pool.memory.free),
      ],
    },
  ];
  return (
    <table className={TABLE}>
      <caption className="sr-only">{t`pool usage`}</caption>
      <thead>
        <tr className={HEAD_ROW}>
          <th scope="col" className={TH}>
            {t`resource`}
          </th>
          <th scope="col" className={TH}>
            {t`limit`}
          </th>
          <th scope="col" className={TH}>
            {t`reserved`}
          </th>
          <th scope="col" className={TH}>
            {t`used`}
          </th>
          <th scope="col" className={TH}>
            {t`free`}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.key} className={BODY_ROW} data-testid={`usage-${r.key}`}>
            <th scope="row" className={`${TH} text-ink-dim`}>
              {r.name}
            </th>
            {r.off ? (
              <td className={TD} colSpan={4}>
                {off}
              </td>
            ) : (
              r.cells.map((c, i) => (
                <td key={i} className={TD}>
                  {c}
                </td>
              ))
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function share(workers: number, memMb: number): string {
  return `${String(workers)} / ${fmtMb(memMb)}`;
}

/** The holder cell: engine and id, a link to the session once it has a uuid. */
function HolderName({ h }: { h: PoolHolder }): JSX.Element {
  const label = `${h.engine} #${String(h.id)}`;
  if (h.uuid === '') return <span>{label}</span>;
  return (
    <Link to={`/sessions/${h.uuid}`} className="text-brand underline-offset-2 hover:underline">
      {label}
    </Link>
  );
}

/** Actual usage, amber where it is above the budget the session was told. */
function Actual({ h }: { h: PoolHolder }): JSX.Element {
  const { t } = useLingui();
  const a = h.actual;
  if (a === null) return <span className="text-ink-faint">—</span>;
  const overWorkers = h.budgetWorkers > 0 && a.workers > h.budgetWorkers;
  const overMem = h.budgetMemMb > 0 && a.rssMb > h.budgetMemMb;
  const over = overWorkers || overMem;
  return (
    <span className={over ? 'text-amber' : undefined} data-over={over ? 'true' : undefined}>
      {t`${a.procs} procs · ${a.workers} workers · ${fmtMb(a.rssMb)}`}
      <span className="text-ink-faint"> · {fmtAgo(a.sampledAt)}</span>
    </span>
  );
}

/** Holders (withReserved) and unpooled sessions (without) share one table. */
function HoldersTable({ rows, withReserved }: { rows: PoolHolder[]; withReserved: boolean }): JSX.Element {
  const { t } = useLingui();
  return (
    <table className={TABLE}>
      <thead>
        <tr className={HEAD_ROW}>
          <th scope="col" className={TH}>
            {t`session`}
          </th>
          <th scope="col" className={TH}>
            {t`kind`}
          </th>
          {withReserved && (
            <th scope="col" className={TH}>
              {t`reserved`}
            </th>
          )}
          <th scope="col" className={TH}>
            {t`budget`}
          </th>
          <th scope="col" className={TH}>
            {t`requested`}
          </th>
          <th scope="col" className={TH}>
            {t`actual`}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((h) => (
          <tr key={h.key} className={BODY_ROW} data-testid={`holder-${h.key}`}>
            <td className={TD}>
              <HolderName h={h} />
            </td>
            <td className={TD}>{h.kind}</td>
            {withReserved && <td className={TD}>{share(h.workers, h.memMb)}</td>}
            <td className={TD}>{share(h.budgetWorkers, h.budgetMemMb)}</td>
            <td className={TD}>
              {h.requested === null ? (
                <span className="text-ink-faint">—</span>
              ) : (
                <>
                  {share(h.requested.workers, h.requested.memMb)}
                  {h.source !== '' && <span className="text-ink-faint"> · {h.source}</span>}
                </>
              )}
            </td>
            <td className={TD}>
              <Actual h={h} />
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Newest first, at most MAX_REFUSALS. The server already orders them; sort anyway. */
export function recentRefusals(refusals: PoolRefusal[]): PoolRefusal[] {
  return [...refusals].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)).slice(0, MAX_REFUSALS);
}

function RefusalsTable({ refusals }: { refusals: PoolRefusal[] }): JSX.Element {
  const { t } = useLingui();
  return (
    <table className={TABLE}>
      <thead>
        <tr className={HEAD_ROW}>
          <th scope="col" className={TH}>
            {t`when`}
          </th>
          <th scope="col" className={TH}>
            {t`kind`}
          </th>
          <th scope="col" className={TH}>
            {t`key`}
          </th>
          <th scope="col" className={TH}>
            {t`resource`}
          </th>
          <th scope="col" className={TH}>
            {t`free / requested`}
          </th>
        </tr>
      </thead>
      <tbody>
        {refusals.map((r, i) => (
          <tr key={`${r.at}-${r.key}-${String(i)}`} className={BODY_ROW} data-testid="refusal">
            <td className={`${TD} text-ink-faint`}>{fmtAgo(r.at)}</td>
            <td className={TD}>{r.kind}</td>
            <td className={`${TD} break-all`}>{r.key}</td>
            <td className={TD}>{r.resource}</td>
            <td className={TD} data-testid="refusal-detail">
              {r.detail !== undefined && r.detail !== '' ? r.detail : `${String(r.free)} / ${String(r.requested)}`}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function PoolUsage({ pool }: { pool: ResourcePoolStatus }): JSX.Element {
  const refusals = recentRefusals(pool.refusals);
  const unpooled = pool.unpooled ?? [];
  return (
    <div className="flex flex-col gap-3">
      {pool.overReserved && (
        <div
          role="status"
          className="rounded-xl border border-dashed border-amber/45 px-3.5 py-3 font-mono text-[11px] text-amber"
        >
          <Trans>reserved exceeds the limit — new sessions are refused until runs finish</Trans>
        </div>
      )}
      {pool.warnings.length > 0 && (
        <ul className="flex flex-col gap-1 font-mono text-[11px] text-amber">
          {pool.warnings.map((w) => (
            <li key={w}>{w}</li>
          ))}
        </ul>
      )}

      <Card title={<Trans>usage</Trans>}>
        <UsageTable pool={pool} />
      </Card>

      <Card title={<Trans>reservations</Trans>}>
        {pool.holders.length === 0 ? (
          <CardEmpty>
            <Trans>no session holds a share of the pool</Trans>
          </CardEmpty>
        ) : (
          <HoldersTable rows={pool.holders} withReserved />
        )}
      </Card>

      <Card title={<Trans>Not governed by the pool</Trans>}>
        {unpooled.length === 0 ? (
          <CardEmpty>
            <Trans>none</Trans>
          </CardEmpty>
        ) : (
          <HoldersTable rows={unpooled} withReserved={false} />
        )}
      </Card>

      <Card title={<Trans>recent refusals</Trans>}>
        {refusals.length === 0 ? (
          <CardEmpty>
            <Trans>no refusals since the daemon started</Trans>
          </CardEmpty>
        ) : (
          <RefusalsTable refusals={refusals} />
        )}
      </Card>
    </div>
  );
}
