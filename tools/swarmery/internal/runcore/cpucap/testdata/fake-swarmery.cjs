#!/usr/bin/env node
'use strict';
// A stand-in for the real `swarmery` binary, driven entirely by env vars so the
// lease shim tests never need a live daemon:
//
//   FAKE_SWARMERY_LOG     path appended with one line per invocation ("acquire"
//                         or "release <id>") — what the tests count calls by.
//   FAKE_SWARMERY_FAIL    non-empty: every `lease acquire` exits 1 with nothing
//                         on stdout, simulating an unreachable daemon.
//
// `lease acquire` otherwise prints {"id":"lease-1","workers":<cap-1>} — one
// fewer than --want, so a test can tell the GRANTED cap apart from the static
// one it replaced. `lease release <id>` always exits 0.
const fs = require('fs');

function log(line) {
  var p = process.env.FAKE_SWARMERY_LOG;
  if (p) fs.appendFileSync(p, line + '\n');
}

var args = process.argv.slice(2);
if (args[0] !== 'lease') {
  process.stderr.write('fake-swarmery: unsupported command ' + args.join(' ') + '\n');
  process.exit(2);
}

if (args[1] === 'acquire') {
  log('acquire');
  if (process.env.FAKE_SWARMERY_FAIL) {
    process.exit(1);
  }
  var wantIdx = args.indexOf('--want');
  var want = wantIdx >= 0 ? parseInt(args[wantIdx + 1], 10) : 1;
  var granted = Math.max(1, want - 1);
  process.stdout.write(JSON.stringify({ id: 'lease-1', workers: granted }));
  process.exit(0);
}

if (args[1] === 'release') {
  log('release ' + args[2]);
  process.exit(0);
}

process.stderr.write('fake-swarmery: unsupported lease subcommand ' + args[1] + '\n');
process.exit(2);
