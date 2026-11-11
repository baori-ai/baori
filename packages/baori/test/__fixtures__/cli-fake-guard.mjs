import { appendFileSync, readFileSync } from 'node:fs'
import { createServer } from 'node:http'
import process from 'node:process'
import { setInterval } from 'node:timers'

const arg = (name) => process.argv[process.argv.indexOf(name) + 1]
const mode = process.env.FAKE_GUARD ?? 'serves'

if (process.argv[2] === 'mcp') {
  const script = JSON.parse(readFileSync(process.env.FAKE_MCP, 'utf8'))
  const names = process.argv.slice(6)
  const env = Object.fromEntries(
    Object.entries(process.env).filter(
      ([key]) => !/^FAKE_|^__CF|^(PWD|OLDPWD|SHLVL|_|NODE_V8_COVERAGE)$/.test(key),
    ),
  )
  const seen = {
    verb: process.argv[3],
    file: process.argv[5],
    names,
    env,
    input: readFileSync(0, 'utf8'),
  }
  appendFileSync(`${process.env.FAKE_MCP}.seen`, `${JSON.stringify(seen)}\n`)
  const answer = script[[process.argv[3], ...names].join(' ')] ?? {
    exit: 2,
    err: 'guard mcp: no such answer',
  }
  if (answer.err !== undefined) process.stderr.write(`${answer.err}\n`)
  process.stdout.write(answer.raw ?? JSON.stringify(answer))
  process.exit(answer.exit ?? 0)
}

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
