#!/usr/bin/env node
// Downloads the commitx-connect binary for this system once (checked against the release's SHA256SUMS), then runs it with the same arguments.
const { execFileSync } = require('child_process');
const crypto = require('crypto');
const fs = require('fs');
const os = require('os');
const path = require('path');
const https = require('https');

const version = require('../package.json').version;
const base = process.env.COMMITX_RELEASE_URL || `https://github.com/HelloSandeep29/commitx-connect/releases/download/v${version}`;
const plat = { linux: 'linux', darwin: 'darwin', win32: 'windows' }[process.platform];
const arch = { x64: 'amd64', arm64: 'arm64' }[process.arch];
if (!plat || !arch) { console.error(`Unsupported system ${process.platform}/${process.arch}`); process.exit(1); }
const name = `commitx-connect-${plat}-${arch}${plat === 'windows' ? '.exe' : ''}`;
const dir = path.join(os.homedir(), '.commitx', 'bin', version);
const bin = path.join(dir, name);

function get(url) {
  return new Promise((resolve, reject) => {
    https.get(url, (res) => {
      if (res.statusCode >= 300 && res.statusCode < 400 && res.headers.location) return resolve(get(res.headers.location));
      if (res.statusCode !== 200) return reject(new Error(`${url}: ${res.statusCode}`));
      const parts = [];
      res.on('data', (c) => parts.push(c));
      res.on('end', () => resolve(Buffer.concat(parts)));
    }).on('error', reject);
  });
}

async function ensure() {
  if (fs.existsSync(bin)) return;
  const [file, sums] = await Promise.all([get(`${base}/${name}`), get(`${base}/SHA256SUMS`)]);
  const line = sums.toString().split('\n').find((l) => l.trim().endsWith(' ' + name));
  const want = line && line.trim().split(/\s+/)[0];
  const got = crypto.createHash('sha256').update(file).digest('hex');
  if (!want || want !== got) throw new Error('Checksum mismatch: not installing.');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(bin, file, { mode: 0o755 });
}

ensure().then(() => {
  try { execFileSync(bin, process.argv.slice(2), { stdio: 'inherit' }); }
  catch (e) { process.exit(typeof e.status === 'number' ? e.status : 1); }
}).catch((e) => { console.error('commitx-connect:', e.message); process.exit(1); });
