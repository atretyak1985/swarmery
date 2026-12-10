#!/usr/bin/env node
'use strict';
// Trivial child: by the time this runs, NODE_OPTIONS has already --required
// cpu-cap.cjs for THIS process too, same as the parent. It never acquires a
// lease of its own (SWARMERY_LEASE_HELD is already set in its inherited env),
// so it just reports the cap it ended up with.
process.stdout.write(JSON.stringify({ who: 'child', cpus: require('os').cpus().length }));
