import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { printDoctor } from '../src/cli/doctor/doctor-command.js'
import { doctorReport, type DoctorReport } from '../src/cli/doctor/doctor-report.js'
import { signInRows } from '../src/cli/doctor/doctor-signins.js'
import { doctorLines } from '../src/cli/doctor/doctor-table.js'
import { driverRows, unreadStore, type StoreLine } from '../src/cli/doctor/doctor-store.js'
import { connectionHealth } from '../src/connections/health.js'
import { pinnedPlan } from './__fixtures__/knowledge-support.js'
import { keep } from './cli-support.js'
import { chatBlock, installedFiles } from './connectors/package-support.js'

const HELP = 'Open the vendor dashboard, then Developers, then API keys, and copy a test key.'

/** A project with a chat connector package, one chat connection missing its key and one plan. */
function shop(options: {
  help?: string
  plan?: unknown
  connections?: string[]
  block?: object
  desk?: object
}) {
  const root = mkdtempSync(join(tmpdir(), 'baori-docker-doctor-'))
  const block = {
    ...chatBlock(),
    ...options.block,
    ...(options.help === undefined ? {} : { test_key_help: options.help }),
  }
  const files = installedFiles({ '@acme/baori-connector-chat': block })
  for (const [name, body] of Object.entries(files)) {
    mkdirSync(join(root, name, '..'), { recursive: true })
    writeFileSync(join(root, name), body)
  }
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  const connection = {
    driver: 'chat',
    settings: {},
    env: [{ setting: 'key', key: 'CHAT_KEY', fallback: false }],
    hosts: ['api.example'],
    ...options.desk,
  }
  writeFileSync(
    join(root, '.baori/connections.json'),
    JSON.stringify({ format: 1, connections: { desk: connection } }),
  )
  const own = {
    plan: 1,
    agent: 'a',
    version: '1.0.0',
    ...(options.connections === undefined ? {} : { connections: options.connections }),
    steps: [{ id: 's', kind: 'tool', tool: 'x', access: 'read' }],
  }
  writeFileSync(join(root, '.baori/plans/a.json'), JSON.stringify(options.plan ?? own))
  return {
    root,
    drop: (): void => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const sourced = pinnedPlan({
  sources: [{ kind: 'connection', location: 'Policies', connection: 'desk' }],
})

const base = (mode: 'fakes' | 'live'): DoctorReport => ({
  doctor: 1,
  mode,
  ready: true,
  connections: [],
})

void test('AC-201: a grey connection whose package carries test_key_help prints it under Fix; without it the Fix line is unchanged', () => {
  const { root, drop } = shop({ help: HELP, connections: ['desk:read'] })
  try {
    const lines = doctorLines(doctorReport({ root, mode: 'live', environment: {} }))
    const at = lines.findIndex((line) => line.startsWith('  Fix: Set CHAT_KEY'))
    assert.ok(at > 0)
    assert.equal(lines[at + 1], `  Test key: ${HELP}`)
  } finally {
    drop()
  }
  const plain = shop({ connections: ['desk:read'] })
  try {
    const lines = doctorLines(doctorReport({ root: plain.root, mode: 'live', environment: {} }))
    assert.equal(lines.filter((line) => line.includes('Test key')).length, 0)
    assert.ok(lines.some((line) => line.startsWith('  Fix: Set CHAT_KEY')))
  } finally {
    plain.drop()
  }
})

void test('AC-201: connectionHealth carries the help of the driver verbatim', () => {
  const connection = { driver: 'chat', settings: {}, env: [], hosts: ['a.example'] }
  const rows = connectionHealth({ format: 1, connections: { desk: connection } } as never, {
    granted: new Set(),
    present: new Set(),
    helps: new Map([['chat', HELP]]),
  })
  assert.equal(rows[0]?.help, HELP)
})

void test('AC-202: a connection used only as a plan knowledge source counts as granted and shows grey with its key fix', () => {
  const { root, drop } = shop({ plan: sourced })
  try {
    const report = doctorReport({ root, mode: 'live', environment: {} })
    const row = report.connections[0]
    assert.ok(row)
    assert.equal(row.granted, true)
    assert.equal(row.state, 'grey')
    assert.match(row.fix ?? '', /Set CHAT_KEY/u)
    assert.equal(report.ready, false)
  } finally {
    drop()
  }
})

void test('AC-203: on fakes the memory and knowledge rows say they are kept for this dev session only', () => {
  const driver = { driver: 'memory', durable: false, meaning: false }
  const store = {
    kind: 'embedded',
    at: 'storage/baori.db',
    version: 1,
    current: 1,
    ok: true,
    memory: driver,
    knowledge: driver,
  }
  const kept = 'fakes: kept for this dev session only; live mode keeps it in the embedded store'
  assert.deepEqual(driverRows(store, 'fakes'), ['Memory:', `○ ${kept}`, 'Knowledge:', `○ ${kept}`])
  assert.notDeepEqual(driverRows(store, 'live'), driverRows(store, 'fakes'))
  assert.ok(doctorLines({ ...base('fakes'), store }).includes(`○ ${kept}`))
})

void test('AC-13: on fakes doctor names the store this project keeps it in on live mode, and none when that one was not read', () => {
  const driver = { driver: 'fake', durable: false, meaning: false }
  const read = { at: 'here', version: 1, current: 1, ok: true }
  const held = { memory: driver, knowledge: driver }
  const named = (line: StoreLine): string[] =>
    doctorLines({ ...base('fakes'), store: { ...line, ...held } }).filter((row) =>
      row.startsWith('○ fakes: '),
    )
  const twice = (row: string): string[] => [row, row]
  const kept = '○ fakes: kept for this dev session only'
  assert.deepEqual(
    named({ ...read, kind: 'embedded' }),
    twice(`${kept}; live mode keeps it in the embedded store`),
  )
  assert.deepEqual(
    named({ ...read, kind: 'postgres' }),
    twice(`${kept}; live mode keeps it in the postgres store`),
  )
  assert.deepEqual(named(unreadStore('it did not start')), twice(kept))
})

void test('AC-205: sign-ins that could not be read print one grey row with the guard first line', () => {
  const rows = signInRows({
    redirect: '',
    connections: [],
    unread: 'BAORI_MEMORY_KEY is not set',
  })
  assert.deepEqual(rows, [
    'Sign-ins:',
    '○ grey  the sign-ins were not read: BAORI_MEMORY_KEY is not set',
  ])
})

void test('AC-206: printDoctor heads the table by the mode and prints no fakes heading on live', () => {
  const { root, drop } = shop({ connections: ['desk:read'] })
  try {
    const report = doctorReport({ root, mode: 'fakes', environment: {} })
    const live = keep(root)
    printDoctor(report, live, 'live')
    assert.equal(live.lines[0]?.startsWith('Connections, judged for live mode'), true)
    assert.ok(!live.lines.join('\n').includes('for information only'))
    const fakes = keep(root)
    printDoctor(report, fakes, 'fakes')
    assert.equal(fakes.lines[0]?.includes('for information only'), true)
  } finally {
    drop()
  }
})

// @obligation AC-13
void test('AC-13: a grey MCP connection prints the test key help of the package that backs it, and no other', () => {
  const backed = {
    driver: 'mcp',
    settings: { package: '@acme/baori-connector-chat', url: 'https://mcp.example' },
  }
  const helpLines = (desk: object): string[] => {
    const { root, drop } = shop({ help: HELP, connections: ['desk:read'], desk })
    try {
      const lines = doctorLines(doctorReport({ root, mode: 'live', environment: {} }))
      return lines.filter((line) => line.includes('Test key'))
    } finally {
      drop()
    }
  }
  assert.deepEqual(helpLines(backed), [`  Test key: ${HELP}`])
  const other = {
    ...backed,
    settings: { ...backed.settings, package: '@acme/baori-connector-other' },
  }
  assert.deepEqual(helpLines(other), [])
})

// @obligation AC-13
void test('AC-13: an account that fails its shape is called misshapen by doctor, never missing', () => {
  const block = { accountField: 'locationId' }
  const { root, drop } = shop({ block, desk: { settings: { account: '<location id>' } } })
  try {
    assert.throws(
      () => doctorReport({ root, mode: 'live', environment: {} }),
      (error: Error) =>
        error.message ===
        'Connection desk in config/connections.ts has an account that is not a plain vendor id: give the locationId of the account, 1 to 64 letters, digits, hyphens or underscores.',
    )
  } finally {
    drop()
  }
})
