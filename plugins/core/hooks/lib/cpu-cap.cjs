'use strict';
// cpu-cap.cjs — caps the CPU count Node reports, so a test runner that sizes
// its worker pool from the machine (jest: availableParallelism() - 1, vitest:
// availableParallelism(), playwright: cpus().length / 2) sizes it from the
// session's budget instead. Same logic as the control plane's copy.
//
// Loaded through NODE_OPTIONS=--require=<file>, which test-worker-budget.sh
// prefixes to a command whose workers no flag can reach. The cap comes from the
// file's own name, cpu-cap-<n>.cjs (a copy the hook writes beside it), because
// NODE_OPTIONS is the one channel turbo/nx strict env modes pass on; the env var
// SWARMERY_CPU_CAP also counts. Lowest valid cap wins; none at all: no-op.
//
// It only ever LOWERS the count, and a second load can only lower it further.
// It never throws — a preload that throws kills the process it was meant to tame.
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
