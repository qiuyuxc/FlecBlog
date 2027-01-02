'use strict';

const http = require('node:http');
const { timingSafeEqual } = require('node:crypto');
const { GatewayError } = require('./routes');
const { invoke } = require('./upstream');
const { neteaseRoutes } = require('./netease');
const { kugouRoutes } = require('./kugou');

async function readBody(request) {
  if (request.headers['content-type']?.split(';')[0].trim().toLowerCase() !== 'application/json') {
    throw new GatewayError(415);
  }
  const chunks = [];
  let size = 0;
  for await (const chunk of request) {
    size += chunk.length;
    if (size > 32 << 10) throw new GatewayError(413);
    chunks.push(chunk);
  }
  try {
    return JSON.parse(Buffer.concat(chunks).toString('utf8'));
  } catch {
    throw new GatewayError(400);
  }
}

function createServer({ token = '', neteaseRequest, kugouRequest, log = console.info } = {}) {
  const routes = { ...neteaseRoutes(neteaseRequest), ...kugouRoutes(kugouRequest) };
  const expected = Buffer.from(`Bearer ${token}`);
  return http.createServer({ headersTimeout: 5000, requestTimeout: 10000 }, async (req, res) => {
    res.setHeader('Content-Type', 'application/json; charset=utf-8');
    res.setHeader('Cache-Control', 'private, no-store');
    res.setHeader('X-Content-Type-Options', 'nosniff');
    if (req.method === 'GET' && req.url === '/health') {
      res.end(JSON.stringify({ status: 'ok' }));
      return;
    }
    const path = req.url.replace(/\?timestamp=\d+$/, '');
    const started = Date.now();
    let body;
    try {
      if (token) {
        const actual = Buffer.from(req.headers.authorization || '');
        // 401 在 Flec 中表示音乐账号过期。网关鉴权失败应保留站长授权。
        if (actual.length !== expected.length || !timingSafeEqual(actual, expected)) throw new GatewayError(403);
      }
      if (!Object.hasOwn(routes, path)) throw new GatewayError(404);
      if (req.method !== 'POST') throw new GatewayError(405);
      body = await invoke(routes[path], await readBody(req), res);
    } catch (error) {
      const failure = error instanceof GatewayError ? error : new GatewayError(502);
      res.statusCode = failure.status;
      body = failure.body;
    }
    if (Object.hasOwn(routes, path)) {
      const code = body.error_code ?? body.errcode ?? body.code ?? body.status;
      log(`${path} http=${res.statusCode} code=${code} ${Date.now() - started}ms`);
    }
    res.end(JSON.stringify(body));
  });
}

if (require.main === module) {
  const host = process.env.HOST || '127.0.0.1';
  const port = Number(process.env.PORT || 3300);
  const server = createServer({ token: process.env.MUSIC_GATEWAY_TOKEN?.trim() });
  server.listen(port, host, () => console.info(`Flec music gateway listening on ${host}:${port}`));
}

module.exports = { createServer };
