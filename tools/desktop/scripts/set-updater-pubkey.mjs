// Put the updater's public key into tauri.conf.json (make updater-key).
import { readFileSync, writeFileSync } from 'node:fs';

const conf = new URL('../src-tauri/tauri.conf.json', import.meta.url);
const key = readFileSync(process.argv[2], 'utf8').trim();
const text = readFileSync(conf, 'utf8');
const empty = '"pubkey": ""';
if (!/^[A-Za-z0-9+/=]+$/.test(key) || !text.includes(empty)) {
  console.error('tauri.conf.json already has a public key, or the key file is not a public key: nothing changed');
  process.exit(1);
}
writeFileSync(conf, text.replace(empty, () => `"pubkey": "${key}"`));
