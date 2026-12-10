// node:test coverage for the heavy-command lease's shim side (Phase 4,
// heavy-command-lease): cpu-cap.cjs's acquire-once-per-session and
// fail-open-when-the-daemon-is-unreachable behaviour. No Go test exercises
// this — it is Node's own os.cpus()/NODE_OPTIONS machinery — so it runs
// standalone:
//
//   node --test internal/runcore/cpucap/testdata/lease_shim.test.mjs
//
// (not part of `go test`; the phase's agent prompt names it as its own
// verification step, separate from the Go packages).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync, writeFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const capCjs = join(here, '..', 'cpu-cap.cjs');
const fakeSwarmery = join(here, 'fake-swarmery.cjs');
const parentCjs = join(here, 'parent.cjs');

function baseEnv(extra) {
  const logPath = join(mkdtempSync(join(tmpdir(), 'lease-shim-')), 'calls.log');
  writeFileSync(logPath, '');
  return {
    env: {
      ...process.env,
      NODE_OPTIONS: '--require=' + capCjs,
      SWARMERY_CPU_CAP: '4',
      SWARMERY_RUN_SESSION: '1',
      SWARMERY_BIN: fakeSwarmery,
      FAKE_SWARMERY_LOG: logPath,
      ...extra,
    },
    logPath,
  };
}

test('a parent with 4 children issues exactly one acquire call', () => {
  const { env, logPath } = baseEnv();
  const r = spawnSync(process.execPath, [parentCjs, '4'], { env, encoding: 'utf8' });
  assert.equal(r.status, 0, r.stderr);

  const log = readFileSync(logPath, 'utf8').trim().split('\n').filter(Boolean);
  const acquires = log.filter((l) => l === 'acquire');
  assert.equal(acquires.length, 1, 'expected exactly one acquire call, got: ' + JSON.stringify(log));

  const results = JSON.parse(r.stdout);
  assert.equal(results.length, 5, 'parent + 4 children');
  // --want was 4 (SWARMERY_CPU_CAP), the fake binary grants want-1 = 3: every
  // process — parent AND each child, which inherited the grant through
  // SWARMERY_CPU_CAP rather than re-acquiring — ends up capped to 3, not 4.
  for (const r of results) {
    assert.equal(r.cpus, 3, JSON.stringify(r) + ': want the granted cap (3), not the static one (4)');
  }
});

test('an unreachable daemon falls back to the static cap with exit code 0', () => {
  const { env, logPath } = baseEnv({ FAKE_SWARMERY_FAIL: '1' });
  const r = spawnSync(process.execPath, [parentCjs, '0'], { env, encoding: 'utf8' });
  assert.equal(r.status, 0, 'the process must still exit 0 when the daemon is unreachable: ' + r.stderr);

  const log = readFileSync(logPath, 'utf8').trim().split('\n').filter(Boolean);
  assert.equal(log.filter((l) => l === 'acquire').length, 1, 'the acquire attempt still happens once');
  assert.equal(log.filter((l) => l.startsWith('release')).length, 0, 'nothing was granted, so nothing is released');

  const results = JSON.parse(r.stdout);
  assert.equal(results[0].cpus, 4, 'falls back to the static SWARMERY_CPU_CAP (4), not the lease');
});

test('without SWARMERY_RUN_SESSION, the shim never calls the daemon (interactive terminals untouched)', () => {
  const { env, logPath } = baseEnv();
  delete env.SWARMERY_RUN_SESSION;
  const r = spawnSync(process.execPath, [parentCjs, '0'], { env, encoding: 'utf8' });
  assert.equal(r.status, 0, r.stderr);

  const log = readFileSync(logPath, 'utf8').trim();
  assert.equal(log, '', 'no daemon call without SWARMERY_RUN_SESSION');

  const results = JSON.parse(r.stdout);
  assert.equal(results[0].cpus, 4, 'the static cap applies unchanged');
});
