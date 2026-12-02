import { describe, expect, it } from 'vitest';
import { graderInputsSummary, sameGraderModel } from './graderInputs';

describe('graderInputsSummary', () => {
  it('says inputs were not recorded for {}, null, undefined and a record without v', () => {
    expect(graderInputsSummary({})).toBe('inputs not recorded');
    expect(graderInputsSummary(null)).toBe('inputs not recorded');
    expect(graderInputsSummary(undefined)).toBe('inputs not recorded');
    expect(graderInputsSummary({ model: 'opus' })).toBe('inputs not recorded');
  });

  it('summarises a full record on one line', () => {
    expect(
      graderInputsSummary({
        v: 1,
        grader: 'review',
        docStripped: ['completion-report', 'forecast-posterior', 'review'],
        diffBase: 'abc1234def',
        hints: ['look-first'],
        manual: true,
      }),
    ).toBe(
      "saw: the document without the executor's report, its forecast and earlier reviews · diff from abc1234 · hints: Look first · manual repeat",
    );
  });

  it('names a round-2 brief when nothing was stripped', () => {
    expect(graderInputsSummary({ v: 1, docStripped: [], hints: ['round2-brief'] })).toBe('saw: round-2 brief');
  });
});

describe('sameGraderModel', () => {
  it('is true only for the same non-empty model', () => {
    expect(sameGraderModel({ model: 'opus' }, { model: 'opus' })).toBe(true);
    expect(sameGraderModel({ model: 'opus' }, { model: 'sonnet' })).toBe(false);
    expect(sameGraderModel({}, {})).toBe(false);
    expect(sameGraderModel(undefined, { model: 'opus' })).toBe(false);
  });
});
