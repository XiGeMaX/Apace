#!/usr/bin/env node
/* 本地开发静态服务器（无打包器：改完刷新即可）。
   node scripts/serve.mjs [dist]   ← 传 dist 就预览构建产物；默认伺服 frontend/ 源码目录。
   /ui-api/* 与 /wails/* 反向代理到 APACE_WEB_API（默认 http://127.0.0.1:8080，即 apace-web 的默认监听）。 */
import { createServer, request as proxyRequest } from 'node:http';
import { createReadStream } from 'node:fs';
import { readFile, stat } from 'node:fs/promises';
import { dirname, extname, join, normalize, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const preview = process.argv[2] === 'dist';
const base = preview ? join(root, 'dist') : root;
const api = process.env.APACE_WEB_API || 'http://127.0.0.1:8080';
const port = Number(process.env.PORT || 5173);

const TYPE = {
  '.html': 'text/html; charset=utf-8', '.css': 'text/css; charset=utf-8', '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8', '.json': 'application/json; charset=utf-8', '.svg': 'image/svg+xml',
  '.png': 'image/png', '.ico': 'image/x-icon', '.txt': 'text/plain; charset=utf-8',
};

async function fileFor(urlPath) {
  const clean = normalize(decodeURIComponent(urlPath)).replace(/^([/\\])+/, '');
  const cand = [];
  if (clean === '' ) cand.push('index.html');
  else cand.push(clean);
  if (!extname(clean)) cand.push('index.html');
  if (!preview) cand.push(join('public', clean));
  for (const rel of cand) {
    const abs = join(base, rel);
    if (abs !== base && !abs.startsWith(base + sep)) continue;
    try { if ((await stat(abs)).isFile()) return abs; } catch { /* next */ }
  }
  return null;
}

const server = createServer(async (req, res) => {
  const url = new URL(req.url, 'http://localhost');
  if (url.pathname.startsWith('/ui-api') || url.pathname.startsWith('/wails')) {
    const target = new URL(url.pathname + url.search, api);
    const up = proxyRequest({
      protocol: target.protocol, hostname: target.hostname, port: target.port, path: target.pathname + target.search,
      method: req.method, headers: { ...req.headers, host: target.host },
    }, (r) => { res.writeHead(r.statusCode || 502, r.headers); r.pipe(res); });
    up.on('error', () => { res.writeHead(502, { 'Content-Type': 'application/json' }); res.end('{"error":{"code":"PROXY_UNAVAILABLE","message":"apace-web is not listening on ' + api + '"}}'); });
    req.pipe(up);
    return;
  }
  const file = await fileFor(url.pathname);
  if (!file) { res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' }); res.end('404'); return; }
  res.writeHead(200, { 'Content-Type': TYPE[extname(file)] || 'application/octet-stream', 'Cache-Control': 'no-store' });
  createReadStream(file).pipe(res);
});

server.listen(port, '127.0.0.1', () => {
  console.log(`apace frontend dev → http://127.0.0.1:${port}  (static: ${preview ? 'dist/' : 'frontend/'}, /ui-api → ${api})`);
});
