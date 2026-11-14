#!/usr/bin/env node
import { spawnSync } from 'node:child_process'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { URL } from 'node:url'

const BASE = ['ANTHROPIC_API_KEY', 'BAORI_STORE_POSTGRES_URL', 'BAORI_MEMORY_KEY']
const DRIVE = ['GOOGLE_DRIVE_CLIENT_ID', 'GOOGLE_DRIVE_CLIENT_SECRET', 'GOOGLE_DRIVE_REFRESH_TOKEN']
const SECRETS = [...BASE, 'OPENAI_API_KEY', ...DRIVE]

const CHECKS = [
  { id: 'AC-16', name: '8.1 check 5, recall across a restart on Postgres', needs: [] },
  { id: 'AC-17', name: '8.2 check 6, search by meaning', needs: ['OPENAI_API_KEY'] },
  { id: 'AC-18', name: '8.2 check 7, a Drive source', needs: DRIVE },
]

const missingOf = (env, names) => names.filter((name) => (env[name] ?? '') === '')

const PAIR = /(\w+)\s*=\s*('(?:[^'\\]|\\.)*'|\S+)/g
const HIDDEN_KEYS = new Set(['host', 'hostaddr', 'user', 'password'])

const pairsOf = (value) =>
  [...value.matchAll(PAIR)]
    .filter(([, key]) => HIDDEN_KEYS.has(key.toLowerCase()))
    .flatMap(([, , raw]) => [raw, raw.replace(/^'|'$/g, '').replace(/\\(.)/g, '$1')])

const partsOf = (value) => {
  if (!URL.canParse(value)) return [value, ...pairsOf(value)]
  const url = new URL(value)
  const { username, password, host, hostname } = url
  const decoded = [username, password].map((part) => decodeURIComponent(part))
  return [value, username, password, ...decoded, host, hostname, hostname.replace(/^\[|\]$/g, '')]
}

const hiddenOf = (env) => {
  const values = new Set()
  for (const name of SECRETS)
    for (const part of partsOf(env[name] ?? ''))
      if (part.length >= 4) values.add(part).add(encodeURIComponent(part))
  return [...values].sort((a, b) => b.length - a.length)
}

const redact = (text, hidden) =>
  hidden.reduce((out, value) => out.split(value).join('[hidden]'), text)

const resultsOf = (tap) => {
  const found = new Map()
  for (const line of tap.split('\n')) {
    const cost = /^\s*# (AC-1[678]) cost (\S+)/.exec(line)
    if (cost) found.set(cost[1], { ...found.get(cost[1]), cost: cost[2] })
    const done = /^(not )?ok \d+ - (AC-1[678])\b/.exec(line)
    if (done) found.set(done[2], { ...found.get(done[2]), passed: done[1] === undefined })
  }
  return found
}

const env = process.env
const missing = missingOf(env, BASE)
if (missing.length > 0) {
  process.stderr.write(
    `live:check stopped before any call: set ${missing.join(', ')}. ` +
      'See docs/instructions/tech-debt/TD-01M7ASCP1PVF9A6MBQ06X9100P.md.\n',
  )
  process.exit(2)
}

const root = resolve(import.meta.dirname, '..')
const file = process.argv[2] ?? join(root, 'test', 'memory-knowledge-live-acceptance.test.ts')
const child = spawnSync(
  join(root, 'node_modules', '.bin', 'tsx'),
  ['--test', '--test-reporter=tap', file],
  { cwd: root, encoding: 'utf8', env: { ...env, BAORI_LIVE_SMOKE: '1' }, maxBuffer: 1 << 26 },
)
const tap = redact(`${child.stdout ?? ''}\n${child.stderr ?? ''}`, hiddenOf(env))
const found = resultsOf(tap)
let failed = child.status !== 0
let total = 0
for (const { id, name, needs } of CHECKS) {
  const lacking = missingOf(env, needs)
  const result = found.get(id)
  if (lacking.length > 0 && result === undefined) {
    process.stdout.write(`${id} ${name}: skipped, set ${lacking.join(', ')}\n`)
    continue
  }
  const passed = result?.passed === true
  failed ||= !passed
  total += Number(result?.cost ?? 0)
  process.stdout.write(
    `${id} ${name}: ${passed ? 'pass' : 'fail'}, cost ${result?.cost ?? 'unknown'}\n`,
  )
}
process.stdout.write(`total cost ${total.toFixed(4)}\n`)
if (failed)
  process.stdout.write(`\nThe test output, with the keys and the store address hidden:\n${tap}\n`)
process.exitCode = failed ? 1 : 0
