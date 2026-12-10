#!/usr/bin/env node
'use strict';
// Spawns N child node processes (default 4), inheriting this process's own
// env — including SWARMERY_LEASE_HELD, which cpu-cap.cjs sets on itself once
// it is granted a lease — then reports the CAP os.cpus() reports after NODE_OPTIONS'
// --require has run, so a test can check both the call count (the log file)
// and the cap every process actually ended up with.
const { spawnSync } = require('child_process');
const path = require('path');

const n = parseInt(process.argv[2] || '4', 10);
const childScript = path.join(__dirname, 'child.cjs');

const results = [{ who: 'parent', cpus: require('os').cpus().length }];

for (let i = 0; i < n; i++) {
  const r = spawnSync(process.execPath, [childScript], { env: process.env, encoding: 'utf8' });
  if (r.status !== 0) {
    process.stderr.write('child ' + i + ' failed: ' + r.stderr + '\n');
    process.exit(1);
  }
  results.push(JSON.parse(r.stdout.trim()));
}

process.stdout.write(JSON.stringify(results));
