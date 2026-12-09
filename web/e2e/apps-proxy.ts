// The apps origin in e2e with Vite (playwright.config.ts): the API serves the
// published apps' pages and files by the request's host (API_APPS_URL), and
// listens on one port, so this forwards the apps origin's port to it, the
// Host header kept, as Caddy's apps site does behind Caddy.
//
// The apps origin is localhost on a port of its own, not apps.localhost: the
// session cookie is SameSite=Strict, and only a page of the same site may send
// it to the hand-over (/api/v1/apps/authorize). Production's two origins,
// apps.gavort.nl and workwear.gavort.nl, are one site; localhost and
// apps.localhost are two, while ports do not count.
import { createServer, request } from 'node:http'

import { apiPort, appsPort } from './env.ts'

createServer((req, res) => {
  const upstream = request({ host: '127.0.0.1', port: apiPort, path: req.url, method: req.method, headers: req.headers }, (answer) => {
    res.writeHead(answer.statusCode ?? 502, answer.headers)
    answer.pipe(res)
  })
  upstream.on('error', () => {
    res.writeHead(502)
    res.end()
  })
  req.pipe(upstream)
}).listen(appsPort, '127.0.0.1')
