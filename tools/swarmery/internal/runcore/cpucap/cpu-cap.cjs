'use strict';
// cpu-cap.cjs — caps the CPU count Node reports, so a test runner that sizes
// its worker pool from the machine (jest: availableParallelism() - 1, vitest:
// availableParallelism(), playwright: cpus().length / 2) sizes it from the
// session's budget instead. Same logic as the control plane's copy.
//
// Loaded through NODE_OPTIONS=--require=<this file>, which test-worker-budget.sh
// prefixes to a command whose workers no flag can reach. It reads
// SWARMERY_CPU_CAP (a positive integer) and does nothing at all when that is
// unset or invalid, so a stray NODE_OPTIONS entry never changes a process.
//
// It only ever LOWERS the count: a machine with fewer CPUs than the cap keeps
// its own count. It never throws — a preload that throws kills the process it
// was meant to tame.
(function capCpus() {
  try {
    var raw = String(process.env.SWARMERY_CPU_CAP || '').trim();
    if (!/^[1-9][0-9]*$/.test(raw)) return;
    var cap = parseInt(raw, 10);
    var os = require('os');
    if (os.__swarmeryCpuCap) return; // loaded twice (NODE_OPTIONS + -r): one patch
    var realCpus = os.cpus;
    var realParallelism = os.availableParallelism;
    os.cpus = function cpus() {
      var list = realCpus.apply(os, arguments);
      return list.length > cap ? list.slice(0, cap) : list;
    };
    if (typeof realParallelism === 'function') {
      os.availableParallelism = function availableParallelism() {
        return Math.min(realParallelism.apply(os, arguments), cap);
      };
    }
    Object.defineProperty(os, '__swarmeryCpuCap', { value: cap });
    // `import { cpus } from 'node:os'` binds to the ESM facade, which is a
    // snapshot of the CJS exports; this re-syncs it with the patched ones.
    require('module').syncBuiltinESMExports();
  } catch (_) {
    // never break the host process
  }
})();
