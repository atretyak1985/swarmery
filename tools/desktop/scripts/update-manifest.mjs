// latest.json for the app updater, printed to stdout:
//   node scripts/update-manifest.mjs <owner/repo> <tag> <version> <dir with the .sig files>
// The app reads it from the release it is about to install
// (core/src/update.rs, MANIFEST_ASSET). A missing signature is an error: no
// platform may be left out silently.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const [repo, tag, version, dir] = process.argv.slice(2);
if (dir === undefined) {
  console.error('usage: update-manifest.mjs <owner/repo> <tag> <version> <dir>');
  process.exit(2);
}

const entry = (file) => ({
  url: `https://github.com/${repo}/releases/download/${tag}/${file}`,
  signature: readFileSync(join(dir, `${file}.sig`), 'utf8').trim(),
});

const mac = entry(`Swarmery-${version}-macos-universal.app.tar.gz`);
const windows = entry(`Swarmery-${version}-windows-x64-setup.exe`);

console.log(
  JSON.stringify(
    {
      version,
      pub_date: new Date().toISOString(),
      platforms: { 'darwin-aarch64': mac, 'darwin-x86_64': mac, 'windows-x86_64': windows },
    },
    null,
    2,
  ),
);
