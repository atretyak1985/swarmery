// "Accept without verdict" (verify-inconclusive-lifecycle, phase 2): the operator
// accepts an inconclusive verification grade without a re-grade, with a reason.
// Mirrors useReverify: ONE hook owns the request and its in-flight state so the
// phase row and the detail panel cannot drift apart. The verdict itself stays
// `inconclusive` server-side; the acceptance only changes how the chip reads.
//
// Eligibility is the server's answer (`phase.canAcceptVerify`) and never
// re-derived here.

import { useCallback, useEffect, useRef, useState } from 'react';
import { acceptPhaseVerify } from '../../api/phasereport';

export interface AcceptVerifyHandlers {
  /** The request is about to go out — clear a stale error for this plan. */
  onStart?: (taskId: number) => void;
  /** 200: the acceptance is stamped; refetch so the chip and the action update. */
  onAccepted: () => void;
  /** The server refused (409) or the request failed: surface its message. */
  onRefused: (taskId: number, e: unknown) => void;
}

export interface AcceptVerify {
  /** Phase ids whose POST is in flight. */
  busy: ReadonlySet<number>;
  start: (taskId: number, phaseId: number, reason: string) => void;
}

/** The control a phase row or panel needs: the request bound to the open plan. */
export interface AcceptVerifyControl {
  busy: ReadonlySet<number>;
  start: (phaseId: number, reason: string) => void;
}

export function useAcceptVerify(handlers: AcceptVerifyHandlers): AcceptVerify {
  const [busy, setBusy] = useState<ReadonlySet<number>>(() => new Set());
  // Read at call time, so a response that lands after the page switched project
  // reloads the current one (same reasoning as useReverify).
  const handlersRef = useRef(handlers);
  useEffect(() => {
    handlersRef.current = handlers;
  });
  const start = useCallback((taskId: number, phaseId: number, reason: string): void => {
    const clear = (): void =>
      setBusy((prev) => {
        const next = new Set(prev);
        next.delete(phaseId);
        return next;
      });
    setBusy((prev) => new Set(prev).add(phaseId));
    handlersRef.current.onStart?.(taskId);
    acceptPhaseVerify(taskId, phaseId, reason.trim()).then(
      () => {
        clear();
        handlersRef.current.onAccepted();
      },
      (e: unknown) => {
        clear();
        handlersRef.current.onRefused(taskId, e);
      },
    );
  }, []);
  return { busy, start };
}
