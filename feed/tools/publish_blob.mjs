// Upload a rendered feed to Vercel Blob under a secret path. Manifest goes last,
// so the cube never sees a half-uploaded set. Only changed files are sent.
//
//   npm i @vercel/blob@2.9.0       (once)
//   BLOB_READ_WRITE_TOKEN=... CUBE_TOKEN=... node tools/publish_blob.mjs out/feed
//
// BLOB_READ_WRITE_TOKEN: Vercel dashboard > Storage > (blob store) > .env tab. Never commit it.
// CUBE_TOKEN: the secret path segment (22+ random chars). Keep it in a password manager, not in git.
import { put } from '@vercel/blob';
import { createHash } from 'node:crypto';
import { readFileSync, readdirSync, writeFileSync, existsSync } from 'node:fs';
import { join } from 'node:path';

const dir = process.argv[2];
const token = process.env.CUBE_TOKEN;
if (!dir || !token || token.length < 22) throw new Error('usage: CUBE_TOKEN=<22+ chars> node tools/publish_blob.mjs <feed dir>');
const statePath = join(dir, '.published.json');
const state = existsSync(statePath) ? JSON.parse(readFileSync(statePath, 'utf8')) : {};
const types = { '.jpg': 'image/jpeg', '.json': 'application/json', '.ogg': 'audio/ogg' };

async function send(name, cache) {
  const body = readFileSync(join(dir, name));
  const sha = createHash('sha1').update(body).digest('hex');
  if (state[name] === sha) return false;
  const ext = name.slice(name.lastIndexOf('.'));
  const r = await put(`cube/${token}/${name}`, body, {
    access: 'public', addRandomSuffix: false, allowOverwrite: true,
    contentType: types[ext] || 'application/octet-stream', cacheControlMaxAge: cache,
  });
  state[name] = sha;
  return r.url;
}

const files = readdirSync(dir).filter(f => /\.jpg$/.test(f));
if (existsSync(join(dir, 'audio'))) files.push(...readdirSync(join(dir, 'audio')).filter(f => /\.ogg$/.test(f)).map(f => `audio/${f}`));
let n = 0, base = '';
for (const f of files) {
  const url = await send(f, f.startsWith('card-') ? 300 : 30 * 86400); // daily cards short cache
  if (url) { n++; base ||= url.slice(0, url.lastIndexOf('/')); }
}
const murl = await send('manifest.json', 60);
writeFileSync(statePath, JSON.stringify(state));
console.log(`uploaded ${n} files${murl ? ' + manifest' : ''}`);
if (murl) console.log('manifest:', murl);
