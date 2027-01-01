import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { doctorCommand } from '../src/cli/doctor/doctor-command.js'
import { doctorReport } from '../src/cli/doctor/doctor-report.js'
import { doctorLines } from '../src/cli/doctor/doctor-table.js'
import { main } from '../src/cli/main.js'
import { environmentKeys, type Environment } from '../src/config.js'
import { keep } from './cli-support.js'
import { addLocalDriver, localConnections, START_LOCAL } from './model-support.js'

const SECRET = `sentinel-${'s'.repeat(88)}`

const compiled = {
  format: 1,
  connections: {
    carrier: {
      driver: 'http',
      settings: {},
      env: [
        { setting: 'token', key: 'CARRIER_TOKEN', fallback: false },
        { setting: 'region', key: 'CARRIER_REGION', fallback: true },
      ],
      hosts: ['api.carrier.example'],
    },
    maps: {
      driver: 'http',
      settings: {},
      env: [{ setting: 'k', key: 'MAPS_KEY', fallback: false }],
    },
    shop: { driver: 'fakes', settings: {}, env: [] },
  },
}

const steps = [{ id: 'a', kind: 'tool', tool: 'x', access: 'read' }]

const plan = (grants: readonly string[]): string =>
  JSON.stringify({ plan: 1, agent: 'desk', version: '1.0.0', connections: grants, steps })

function project(grants: readonly string[], dotenv = ''): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  writeFileSync(join(root, '.baori/connections.json'), JSON.stringify(compiled))
  writeFileSync(join(root, '.baori/plans/desk.json'), plan(grants))
  writeFileSync(join(root, '.env'), dotenv)
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

async function doctor(
  grants: readonly string[],
  options: { args?: string[]; env?: Environment; dotenv?: string } = {},
) {
  const { root, drop } = project(grants, options.dotenv)
  const io = keep(root)
  const args = options.args ?? []
  try {
    const flags = { json: args.includes('--json'), fakes: args.includes('--fakes') }
    const code = await doctorCommand(flags, io, options.env ?? {})
    return { code, lines: io.lines }
  } finally {
    drop()
  }
}

void test('AC-12: doctor exits 1 on a grey granted connection, 0 otherwise and 0 with --fakes', async () => {
  const set = { CARRIER_TOKEN: 'x', MAPS_KEY: 'y' }
  assert.equal((await doctor(['carrier:read'])).code, 1)
  assert.equal((await doctor(['carrier:read'], { env: set })).code, 0)
  assert.equal((await doctor(['shop:read'])).code, 0)
  assert.equal((await doctor(['carrier:read'], { args: ['--fakes'] })).code, 0)
})

void test('AC-11: a grey row names the missing key and its one fix line, a green row is ready', async () => {
  const { lines } = await doctor(['carrier:write', 'shop:read'])
  assert.deepEqual(lines, [
    'Connections, judged for live mode:',
    '○ grey  carrier (http, granted): CARRIER_TOKEN not set',
    '  Fix: Set CARRIER_TOKEN in .env or the environment, then run baori doctor again.',
    '○ grey  maps (http, not granted): no hosts stated',
    "  Fix: Add hosts: ['api.example.com'] to maps in config/connections.ts, then run baori build.",
    '● green  shop (fakes, granted): ready',
    'A granted connection is grey, so live mode is not ready.',
  ])
})

void test('AC-67: a local model with no address is told how to start its server, and nothing of a test key', () => {
  const { root, drop } = project(['local:read'])
  try {
    addLocalDriver(root)
    writeFileSync(join(root, '.baori/connections.json'), JSON.stringify(localConnections))
    const report = doctorReport({ root, mode: 'live', environment: {} })
    const rows = doctorLines(report)
    assert.ok(rows.includes(`  Local model: ${START_LOCAL}`), rows.join('\n'))
    assert.doesNotMatch(rows.join('\n'), /\bkeys?\b/iu)
    assert.equal(report.connections[0]?.help, undefined)
  } finally {
    drop()
  }
})

void test('AC-13: doctor --json prints the versioned shape', async () => {
  const { lines } = await doctor(['shop:read'], { args: ['--json'], env: { CARRIER_TOKEN: 'x' } })
  assert.equal(lines.length, 1)
  assert.deepEqual(JSON.parse(lines[0] ?? ''), {
    doctor: 1,
    mode: 'live',
    ready: true,
    connections: [
      { name: 'carrier', driver: 'http', state: 'green', granted: false, missing: [], fix: null },
      {
        name: 'maps',
        driver: 'http',
        state: 'grey',
        granted: false,
        missing: ['no hosts stated'],
        fix: "Add hosts: ['api.example.com'] to maps in config/connections.ts, then run baori build.",
      },
      { name: 'shop', driver: 'fakes', state: 'green', granted: true, missing: [], fix: null },
    ],
  })
})

void test('AC-14: no table, JSON or error line holds an env value, part of it or its length', async () => {
  const printed = [
    ...(await doctor(['carrier:read'], { dotenv: `CARRIER_TOKEN=${SECRET}\n` })).lines,
    ...(await doctor(['carrier:read'], { args: ['--json'], env: { MAPS_KEY: SECRET } })).lines,
  ].join('\n')
  for (const part of [SECRET, SECRET.slice(0, 12), SECRET.slice(-12), String(SECRET.length)]) {
    assert.ok(!printed.includes(part), part)
  }
})

void test('AC-3: the process environment wins over .env, and an empty value is no value', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-env-'))
  try {
    writeFileSync(join(root, '.env'), 'A=from-file\nB=\nC=from-file\n')
    const keys = environmentKeys(root, { A: '', B: 'from-process', D: 'from-process' })
    assert.deepEqual([...keys].sort(), ['B', 'C', 'D'])
    rmSync(join(root, '.env'))
    assert.deepEqual([...environmentKeys(root, { A: 'x' })], ['A'])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('doctor with no build, a broken file or an unknown driver says what to do', async () => {
  const empty = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  const io = keep(empty)
  assert.equal(await main(['doctor'], io), 1)
  assert.deepEqual(io.errors, [
    'There is no .baori/connections.json yet. Run baori build, then baori doctor.',
  ])
  mkdirSync(join(empty, '.baori'))
  writeFileSync(join(empty, '.baori/connections.json'), '{"format":1}')
  assert.equal(await main(['doctor', '--json'], io), 1)
  assert.match(io.errors.at(-1) ?? '', /^\.baori\/connections\.json is not a file baori doctor/)
  rmSync(empty, { recursive: true, force: true })
  const odd = { format: 1, connections: { s3: { driver: 's3', settings: {}, env: [] } } }
  const { root, drop } = project([])
  writeFileSync(join(root, '.baori/connections.json'), JSON.stringify(odd))
  writeFileSync(join(root, '.baori/plans/bad.json'), '{}')
  assert.equal(await main(['doctor'], keep(root)), 1)
  rmSync(join(root, '.baori/plans/bad.json'))
  const kept = keep(root)
  assert.equal(await main(['doctor', '--fakes'], kept), 0)
  assert.match(kept.lines.join('\n'), /driver s3 not known/)
  writeFileSync(
    join(root, '.baori/connections.json'),
    JSON.stringify({ format: 1, connections: {} }),
  )
  const none = keep(root)
  assert.equal(await main(['doctor'], none), 0)
  assert.equal(none.lines[0], 'No connections are declared in config/.')
  assert.equal(none.lines[1], 'Store:')
  assert.match(
    none.lines[2] ?? '',
    /^● green {2}.*storage\/baori\.db \(embedded, schema 0 of \d+\)/,
  )
  assert.equal(await main(['doctor', '--nope'], keep(root)), 1)
  drop()
})
