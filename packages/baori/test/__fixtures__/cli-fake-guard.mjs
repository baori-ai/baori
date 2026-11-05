import { createServer } from 'node:http'
import process from 'node:process'
import { setInterval } from 'node:timers'

const arg = (name) => process.argv[process.argv.indexOf(name) + 1]
const mode = process.env.FAKE_GUARD ?? 'serves'

if (mode === 'dies') {
  process.stderr.write('listen tcp: the port is taken\n')
  process.exit(3)
}
if (mode === 'silent') process.exit(4)

const server = createServer((_, response) => response.end('{}'))
process.on('SIGTERM', () => {
  process.stdout.write('guard heard the stop\n')
  process.exit(0)
})
if (mode === 'hangs') {
  setInterval(() => undefined, 1000)
  process.stdout.write('fake guard is not serving\n')
} else {
  server.listen(0, '127.0.0.1', () => {
    const { port } = server.address()
    process.stdout.write(`fake pid=${String(process.pid)} worker=${arg('--worker')}\n`)
    process.stderr.write(`msg="serving" addr=127.0.0.1:${String(port)}\n`)
  })
}
