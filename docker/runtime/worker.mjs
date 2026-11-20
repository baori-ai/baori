// A minimal worker bundled into the Lambda image beside the Go guard. It answers the guard's /health probe so the
// guard registers it, and reports its pinned Node version on /version so the bootstrap can prove the worker started.
// The full agent worker is wired separately; this proves the two processes co-start under the RIE.
import http from 'node:http'

const node = globalThis.process

const server = http.createServer((req, res) => {
  if (req.url === '/health') {
    res.writeHead(200, { 'Content-Type': 'application/json' })
    res.end('{"ok":true}')
    return
  }
  if (req.url === '/version') {
    res.writeHead(200, { 'Content-Type': 'text/plain' })
    res.end(node.version)
    return
  }
  res.writeHead(200, { 'Content-Type': 'application/json' })
  res.end('{}')
})

server.listen(4318, '127.0.0.1', () => {
  node.stderr.write('worker listening on 127.0.0.1:4318 node ' + node.version + '\n')
})
