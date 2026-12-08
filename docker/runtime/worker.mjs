// A minimal worker bundled into the Lambda image beside the Go guard. It answers the guard's /health probe so the
// guard registers it, and reports its pinned Node version on /version so the bootstrap can prove the worker started.
// The full agent worker is wired separately; this proves the two processes co-start under the RIE.
//
// It listens on the loopback only, inside the container. BAORI_WORKER_PORT names the port (default 4318); 0 takes any
// free port and writes the bound port to BAORI_WORKER_PORT_FILE (default /tmp/baori-worker.port), which the bootstrap
// waits for. The port is written beside the file and renamed over it, so the bootstrap never reads a half-written port.
import { renameSync, writeFileSync } from 'node:fs'
import http from 'node:http'

const node = globalThis.process
const key = 'BAORI_WORKER_PORT'
const raw = node.env[key] ?? ''
const port = raw === '' ? 4318 : Number(raw)
if (!Number.isInteger(port) || port < 0 || port > 65535 || /\s/.test(raw)) {
  node.stderr.write(key + ' must be a whole number from 0 to 65535, 0 for any free port\n')
  node.exit(2)
}
const portFile = node.env.BAORI_WORKER_PORT_FILE ?? '/tmp/baori-worker.port'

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

server.listen(port, '127.0.0.1', () => {
  const bound = server.address()
  const bornPort = typeof bound === 'object' && bound !== null ? bound.port : port
  if (port === 0) {
    writeFileSync(portFile + '.tmp', String(bornPort))
    renameSync(portFile + '.tmp', portFile)
  }
  node.stderr.write('worker listening on 127.0.0.1:' + bornPort + ' node ' + node.version + '\n')
})
