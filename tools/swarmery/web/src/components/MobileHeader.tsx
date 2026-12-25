// The compact top header both shells draw below `desk`, where the sidebar that carries
// all of this is hidden: the wordmark, the switches, usage and the daemon's state.
//
// On a phone (below `sm`) there is room for the wordmark, usage and one dot. The dot
// keeps the daemon's state as its name; the language and theme switches are on
// /settings, a new project is in the bottom nav's More.

import { useLingui } from '@lingui/react/macro';
import { Link } from 'react-router-dom';
import { MOCK } from '../api';
import { useHealth, versionLabel, versionTitle } from '../lib/health';
import { LanguageToggle } from './LanguageToggle';
import { NewProjectButton } from './NewProjectButton';
import { PluginDriftBadge } from './PluginDriftBadge';
import { ThemeToggle } from './ThemeToggle';
import { UsageChip } from './usage/UsageChip';
import { Wordmark } from './Wordmark';

export function MobileHeader({
  homeLabel,
  newProject = false,
}: {
  /** What the wordmark's link does, for its accessible name. */
  homeLabel: string;
  /** The fleet shell's "+ new project". */
  newProject?: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const { health, unreachable } = useHealth();
  const state = MOCK ? t`mock data` : unreachable ? t`daemon unreachable` : t`daemon healthy`;
  const dot = MOCK ? 'bg-amber' : unreachable ? 'bg-red' : 'animate-pulse-dot bg-green';
  return (
    <header className="header-hairline relative z-20 flex h-14 shrink-0 items-center gap-4 bg-bg px-4 desk:hidden">
      <Link
        to="/"
        aria-label={homeLabel}
        className="flex min-w-0 items-center font-sans text-[16px] leading-none font-extrabold tracking-[0.09em] text-ink uppercase transition-opacity hover:opacity-80"
      >
        <Wordmark />
      </Link>
      <span className="ml-auto flex shrink-0 items-center gap-3">
        <span className="hidden items-center gap-3 sm:flex">
          <LanguageToggle />
          <ThemeToggle />
        </span>
        <UsageChip />
        {newProject && !MOCK && (
          <span className="hidden sm:block">
            <NewProjectButton />
          </span>
        )}
        <span className="flex items-center gap-1.5 font-mono text-[11px] whitespace-nowrap text-ink-dim">
          <span role="img" aria-label={state} data-tip={state} className={`inline-block h-[7px] w-[7px] rounded-full ${dot}`} />
          <span aria-hidden="true" className="hidden sm:inline">
            {state}
          </span>
          {!MOCK && (
            <span className="hidden items-center gap-1.5 sm:flex">
              {health !== null && <span title={versionTitle(health)}>· {versionLabel(health)}</span>}
              <PluginDriftBadge health={health} />
            </span>
          )}
        </span>
      </span>
    </header>
  );
}
