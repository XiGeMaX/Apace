#!/usr/bin/env node
/* Apace 前端构建 · 无打包器（frontend-kit：静态目录就是产物）
   把 index.html / kit/ / app/ / public/ 原样拷进 dist/；Go 侧 //go:embed all:dist 内嵌。
   服务端给非 index 资源设了 immutable 缓存，所以这里给 HTML 里的本地资源加 ?v=<VERSION>-<内容哈希> 破缓存。 */
import { createHash } from 'node:crypto';
import { cp, mkdir, readdir, readFile, rm, stat, writeFile } from 'node:fs/promises';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(root, 'dist');
const version = ((await readFile(join(root, '..', 'VERSION'), 'utf8').catch(() => '0')) || '0').trim();

await rm(dist, { recursive: true, force: true });
await mkdir(dist, { recursive: true });

const html = await readFile(join(root, 'index.html'), 'utf8');
const refs = [...html.matchAll(/\b(href|src)="(?!https?:|\/\/|data:|#)([^"?#]+)"/g)];
async function assetVersion(path) {
  const clean = path.replace(/^\/+/, '');
  for (const candidate of [join(root, clean), join(root, 'public', clean)]) {
    const content = await readFile(candidate).catch(() => null);
    if (content === null) continue;
    return version + '-' + createHash('sha256').update(content).digest('hex').slice(0, 10);
  }
  return version;
}
let stamped = '', cursor = 0;
for (const match of refs) {
  const [whole, attr, path] = match;
  stamped += html.slice(cursor, match.index) + `${attr}="${path}?v=${await assetVersion(path)}"`;
  cursor = match.index + whole.length;
}
stamped += html.slice(cursor);
await writeFile(join(dist, 'index.html'), stamped);

for (const dir of ['kit', 'app']) {
  await cp(join(root, dir), join(dist, dir), { recursive: true });
}
for (const name of await readdir(join(root, 'public'))) {
  await cp(join(root, 'public', name), join(dist, name), { recursive: true });
}

async function walk(dir) {
  const out = [];
  for (const e of await readdir(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) out.push(...await walk(p));
    else out.push(p);
  }
  return out;
}

const files = (await walk(dist)).sort();
let bytes = 0;
for (const f of files) bytes += (await stat(f)).size;
console.log(`dist/ · ${files.length} files · ${(bytes / 1024).toFixed(1)} KiB · v${version}`);
for (const f of files) console.log('  ' + relative(dist, f));
