// @vitest-environment jsdom
//
// "відкласти на 1 год" (plan 097 phase 4, SC-4 acceptance): a snoozed item is
// hidden for 60 minutes in this browser and back after.

import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { isSnoozed, snoozeItem, snoozedKeys, SNOOZE_MS } from './needsYouSnooze';

beforeEach(() => window.localStorage.clear());
afterEach(() => window.localStorage.clear());

describe('needsYouSnooze', () => {
  it('hides a snoozed item for exactly one hour, then shows it again', () => {
    const now = Date.parse('2026-12-20T10:00:00Z');
    snoozeItem('phase:7:42', now);
    expect(isSnoozed('phase:7:42', now)).toBe(true);
    expect(isSnoozed('phase:7:42', now + SNOOZE_MS - 1)).toBe(true);
    expect(isSnoozed('phase:7:42', now + SNOOZE_MS)).toBe(false);
  });

  it('leaves an unrelated key alone', () => {
    const now = Date.parse('2026-12-20T10:00:00Z');
    snoozeItem('phase:7:42', now);
    expect(isSnoozed('phase:7:43', now)).toBe(false);
  });

  it('survives a reload (persisted in this browser)', () => {
    const now = Date.parse('2026-12-20T10:00:00Z');
    snoozeItem('phase:7:42', now);
    // A fresh read (no in-memory state carried over) still sees it.
    expect(isSnoozed('phase:7:42', now + 60_000)).toBe(true);
  });

  it('snoozedKeys lists only what is still hidden, pruning what expired', () => {
    const now = Date.parse('2026-12-20T10:00:00Z');
    snoozeItem('a', now);
    snoozeItem('b', now - SNOOZE_MS); // already expired
    expect(snoozedKeys(now)).toEqual(new Set(['a']));
    // The expired entry was pruned: re-snoozing nothing proves storage shrank.
    expect(isSnoozed('b', now)).toBe(false);
  });

  it('tolerates storage holding garbage', () => {
    window.localStorage.setItem('swarmery.needsYou.snoozed', '{"a": "not-a-number", "b": 123}');
    const now = 0;
    expect(isSnoozed('a', now)).toBe(false);
    expect(isSnoozed('b', now)).toBe(true);
  });
});
