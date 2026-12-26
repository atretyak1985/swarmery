// A phase's check checkout (plan 102, SC-5), read and prepared for the two
// places that list `[MANUAL]` criteria — the Criteria tab and the manual-open
// checklist — so both show the same card and the same copy buttons. It only
// reads (GET) on mount and prepares (POST) on the operator's click: nothing
// here runs a command or ticks a criterion (AD-7).

import { useCallback, useEffect, useRef, useState } from 'react';
import { CheckCheckoutError, fetchCheckCheckout, prepareCheckCheckout } from '../../api';
import type { CheckCheckout } from '../../api/types';

export type ReadyCheckout = Extract<CheckCheckout, { exists: true }>;

/** The refusals that mean "the checkout holds work made in it". */
export type CheckCheckoutRefusal = 'check-checkout-dirty' | 'check-checkout-moved';

export type CheckCheckoutView =
  | { state: 'loading' }
  | { state: 'none' }
  | { state: 'preparing'; checkout: ReadyCheckout | null }
  /** `offline`: the last prepare could not reach the remote (`fetched: false`
   *  on a POST). A GET never fetches, so a read alone is not offline. */
  | { state: 'ready'; checkout: ReadyCheckout; offline: boolean }
  | { state: 'refused'; code: CheckCheckoutRefusal; files: string[]; message: string; checkout: ReadyCheckout | null }
  | { state: 'error'; message: string; checkout: ReadyCheckout | null };

export interface UseCheckCheckout {
  view: CheckCheckoutView;
  /** The checkout once one exists, whatever the last call said — what the copy
   *  buttons need; null before anything is prepared. */
  checkout: ReadyCheckout | null;
  prepare: () => void;
}

function checkoutOf(view: CheckCheckoutView): ReadyCheckout | null {
  return 'checkout' in view ? view.checkout : null;
}

function isRefusal(code: unknown): code is CheckCheckoutRefusal {
  return code === 'check-checkout-dirty' || code === 'check-checkout-moved';
}

/** `enabled` false (no open `[MANUAL]` box) skips the read entirely. */
export function useCheckCheckout(taskId: number, phaseId: number, enabled: boolean): UseCheckCheckout {
  const [view, setView] = useState<CheckCheckoutView>({ state: 'loading' });
  const viewRef = useRef(view);
  viewRef.current = view;

  useEffect(() => {
    if (!enabled) return;
    let live = true;
    setView({ state: 'loading' });
    fetchCheckCheckout(taskId, phaseId)
      .then((cc) => {
        if (live) setView(cc.exists ? { state: 'ready', checkout: cc, offline: false } : { state: 'none' });
      })
      // Only the card reads it: a failed read still leaves the button.
      .catch(() => {
        if (live) setView({ state: 'none' });
      });
    return () => {
      live = false;
    };
  }, [taskId, phaseId, enabled]);

  const prepare = useCallback(() => {
    const previous = checkoutOf(viewRef.current);
    setView({ state: 'preparing', checkout: previous });
    prepareCheckCheckout(taskId, phaseId)
      .then((cc) => {
        setView(cc.exists ? { state: 'ready', checkout: cc, offline: !cc.fetched } : { state: 'none' });
      })
      .catch((e: unknown) => {
        const message = e instanceof Error ? e.message : String(e);
        if (e instanceof CheckCheckoutError && isRefusal(e.code)) {
          setView({ state: 'refused', code: e.code, files: [...e.files], message, checkout: previous });
        } else {
          setView({ state: 'error', message, checkout: previous });
        }
      });
  }, [taskId, phaseId]);

  return { view, checkout: checkoutOf(view), prepare };
}
