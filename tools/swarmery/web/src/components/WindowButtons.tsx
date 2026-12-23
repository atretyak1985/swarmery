// Desktop app on macOS: the window's close, minimise and full-screen buttons, drawn
// by the page in place of the system's. Grey until the pointer is over them, then
// in the system's colors with their signs, as in an IDE. The system's own are grey
// only while the window is inactive, so the shell hides them (lib/desktopBridge.ts).
// While it has not, nothing is drawn here; unmounting brings the system's back.

import { useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { desktopOwnWindowButtons, desktopWindowAction, type WindowAction } from '../lib/desktopBridge';

const SIGNS: Readonly<Record<WindowAction, string>> = {
  close: 'M3.7 3.7l4.6 4.6M8.3 3.7L3.7 8.3',
  minimize: 'M2.8 6h6.4',
  fullscreen: 'M3.4 5.2v3.4h3.4zM8.6 6.8V3.4H5.2z',
};

const COLORS: Readonly<Record<WindowAction, string>> = {
  close: 'group-hover:bg-[#ff5f57]',
  minimize: 'group-hover:bg-[#febc2e]',
  fullscreen: 'group-hover:bg-[#28c840]',
};

export function WindowButtons(): JSX.Element | null {
  const { t } = useLingui();
  const [own, setOwn] = useState(false);

  useEffect(() => {
    let mounted = true;
    void desktopOwnWindowButtons(true).then((accepted) => {
      if (mounted) setOwn(accepted);
    });
    return () => {
      mounted = false;
      void desktopOwnWindowButtons(false);
    };
  }, []);

  if (!own) return null;
  const buttons: readonly [WindowAction, string][] = [
    ['close', t`close window`],
    ['minimize', t`minimize window`],
    ['fullscreen', t`toggle full screen`],
  ];
  return (
    <div className="window-buttons group">
      {buttons.map(([action, label]) => (
        <button
          key={action}
          type="button"
          aria-label={label}
          onClick={() => desktopWindowAction(action)}
          className={`grid h-[13px] w-[13px] cursor-default place-items-center rounded-full bg-ink-faint/70 ${COLORS[action]}`}
        >
          <svg
            aria-hidden="true"
            viewBox="0 0 12 12"
            className="h-full w-full fill-none stroke-black/60 opacity-0 group-hover:opacity-100"
            strokeWidth={1.3}
            strokeLinecap="round"
          >
            <path d={SIGNS[action]} className={action === 'fullscreen' ? 'fill-black/60 stroke-none' : undefined} />
          </svg>
        </button>
      ))}
    </div>
  );
}
