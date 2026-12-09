'use strict';
// cpu-cap.cjs — caps the CPU count Node reports, so a test runner that sizes
// its worker pool from the machine (jest: availableParallelism() - 1, vitest:
// availableParallelism(), playwright: cpus().length / 2) sizes it from the
// session's budget instead. Same logic as the core hook's copy.
//
// Installed by the daemon as cpu-cap.cjs plus one cpu-cap-<n>.cjs per cap it
// hands a session through NODE_OPTIONS=--require=<file>. The cap comes from the
// file's own name, cpu-cap-<n>.cjs (the same bytes under that name), because
// NODE_OPTIONS is the one channel turbo/nx strict env modes pass on; the env var
// SWARMERY_CPU_CAP also counts. Lowest valid cap wins; none at all: no-op.
//
// It only ever LOWERS the count, and a second load can only lower it further.
// It never throws — a preload that throws kills the process it was meant to tame.
//
// Phase 4 (heavy-command-lease): inside a daemon-spawned run session
// (SWARMERY_RUN_SESSION set), the FIRST process to load this file — the parent,
// never a child, which inherits SWARMERY_LEASE_HELD through its environment —
// asks the daemon for a dynamic worker lease instead of holding the static cap
// for its whole life. A lease granted replaces the static cap with however many
// workers the daemon actually handed over; released automatically on exit.
// Daemon unreachable, timed out, or any other failure: caught and ignored, so
// the process runs with the static cap exactly as it did before this phase —
// fail open, never fail closed.
(function capCpus() {
  try {
    var named = /cpu-cap-([0-9]+)\.cjs$/.exec(__filename);
    var cap = 0;
    [process.env.SWARMERY_CPU_CAP, named && named[1]].forEach(function (v) {
      var raw = String(v || '').trim();
      if (!/^[1-9][0-9]*$/.test(raw)) return;
      var n = parseInt(raw, 10);
      if (cap === 0 || n < cap) cap = n;
    });
    if (cap === 0) return;

    if (!process.env.SWARMERY_LEASE_HELD && process.env.SWARMERY_RUN_SESSION) {
      try {
        // The spawned `swarmery lease` call never needs this preload itself —
        // and if SWARMERY_BIN ever resolves to something that would load it
        // too (a test double, a wrapper script), stripping these two env vars
        // is what stops it from recursively trying to acquire its own lease.
        var leaseEnv = Object.assign({}, process.env, { NODE_OPTIONS: '', SWARMERY_RUN_SESSION: '' });
        var out = require('child_process').execFileSync(
          process.env.SWARMERY_BIN || 'swarmery',
          ['lease', 'acquire', '--want', String(cap), '--pid', String(process.pid)],
          { timeout: 15 * 60 * 1000, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], env: leaseEnv }
        );
        var granted = JSON.parse(out);
        if (granted && granted.id && granted.workers > 0) {
          process.env.SWARMERY_LEASE_HELD = granted.id;
          cap = granted.workers;
          // A child inherits this env and skips the acquire call above (its
          // SWARMERY_LEASE_HELD is already set), but still needs the GRANTED
          // cap, not the static one it would otherwise re-derive.
          process.env.SWARMERY_CPU_CAP = String(cap);
          var leaseID = granted.id;
          var binary = process.env.SWARMERY_BIN || 'swarmery';
          process.on('exit', function () {
            try {
              require('child_process').execFileSync(binary, ['lease', 'release', leaseID], { timeout: 2000, env: leaseEnv });
            } catch (_) {
              // best-effort: the daemon's reaper is the backstop for a lease
              // whose release call never ran or never landed.
            }
          });
        }
      } catch (_) {
        // daemon unreachable, timed out, or an unparsable answer: run with the
        // static cap, exactly as every session did before this phase.
      }
    }

    var os = require('os');
    // Own marker: an older preload's numeric __swarmeryCpuCap is wrapped, not
    // trusted, so the lower of the two still wins.
    var st = os.__swarmeryCpuCapState;
    if (st) { // loaded twice (daemon entry + hook entry): one patch, lowest cap
      if (cap < st.cap) st.cap = cap;
      return;
    }
    st = { cap: cap };
    var realCpus = os.cpus;
    var realParallelism = os.availableParallelism;
    os.cpus = function cpus() {
      var list = realCpus.apply(os, arguments);
      return list.length > st.cap ? list.slice(0, st.cap) : list;
    };
    if (typeof realParallelism === 'function') {
      os.availableParallelism = function availableParallelism() {
        return Math.min(realParallelism.apply(os, arguments), st.cap);
      };
    }
    Object.defineProperty(os, '__swarmeryCpuCapState', { value: st });
    // `import { cpus } from 'node:os'` binds to the ESM facade, which is a
    // snapshot of the CJS exports; this re-syncs it with the patched ones.
    require('module').syncBuiltinESMExports();
  } catch (_) {
    // never break the host process
  }
})();
