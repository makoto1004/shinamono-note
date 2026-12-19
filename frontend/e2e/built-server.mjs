// 本番と同じ形（ビルドした画面＋Caddyfile の守りのヘッダー）で画面を出す、確かめ専用のサーバー（2026-12-20）
// 使い方：run.ps1 -Built が起動する。node built-server.mjs <dist> <ポート> <API の URL> <違反を書くファイル>
// CSP（読み込み先を絞る守り）に引っかかると、ブラウザが /csp-report に知らせてくるので、ファイルに書き出す
import { appendFileSync, existsSync, readFileSync, statSync } from 'node:fs';
import { createServer, request } from 'node:http';
import { extname, join, normalize } from 'node:path';

const [dist, port, api, reportFile] = process.argv.slice(2);
const caddy = readFileSync(new URL('../../deploy/Caddyfile', import.meta.url), 'utf8');
const csp = caddy.match(/^\s*Content-Security-Policy "([^"]+)"/m)?.[1];
if (!csp) throw new Error('Caddyfile に Content-Security-Policy がありません');

const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.svg': 'image/svg+xml', '.webp': 'image/webp', '.png': 'image/png', '.jpg': 'image/jpeg', '.ico': 'image/x-icon', '.woff2': 'font/woff2' };

createServer((req, res) => {
  const path = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  if (path === '/csp-report') {
    let body = '';
    req.on('data', (d) => (body += d));
    req.on('end', () => {
      const r = JSON.parse(body)['csp-report'] ?? {};
      appendFileSync(reportFile, `${r['effective-directive']} ${r['blocked-uri']} （${r['document-uri']}）\n`);
      res.writeHead(204).end();
    });
    return;
  }
  if (path.startsWith('/api/')) {
    const up = request(new URL(req.url, api), { method: req.method, headers: req.headers }, (r) => {
      res.writeHead(r.statusCode, r.headers);
      r.pipe(res);
    });
    up.on('error', () => res.writeHead(502).end());
    req.pipe(up);
    return;
  }
  let file = join(dist, normalize(path));
  if (!file.startsWith(dist) || !existsSync(file) || !statSync(file).isFile()) file = join(dist, 'index.html');
  res.writeHead(200, {
    'Content-Type': types[extname(file)] ?? 'application/octet-stream',
    'X-Content-Type-Options': 'nosniff',
    'Content-Security-Policy': `${csp}; report-uri /csp-report`,
  });
  res.end(readFileSync(file));
}).listen(Number(port), '127.0.0.1');