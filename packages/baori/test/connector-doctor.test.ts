import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connection } from '@baori/contract'

import { doctorCommand } from '../src/cli/doctor/doctor-command.js'
import { pinOf, writePin } from '../src/connectors/mcp/pin-file.js'
import { notePin, pinStateOf, pinStateFile } from '../src/connectors/mcp/pin-state.js'
import { keep } from './cli-support.js'
import { create, search } from './connectors/support.js'

const mcp = (key: string): Connection => ({
  driver: 'mcp',
  settings: { url: 'https://mcp.example/mcp' },
  env: [{ setting: 'token', key, fallback: false }],
  hosts: ['mcp.example'],
})

const connections = {
  'a-keyless': mcp('KEYLESS_TOKEN'),
  'b-unpinned': mcp('SET_TOKEN'),
  'c-unchecked': mcp('SET_TOKEN'),
  'd-matching': mcp('SET_TOKEN'),
  'e-changed': mcp('SET_TOKEN'),
  'f-open': { ...mcp('X'), env: [] },
  desk: { driver: 'openapi', settings: { spec: 'specs/desk.json' }, env: [], hosts: ['a.example'] },
}

const plan = JSON.stringify({
  plan: 1,
  agent: 'ticket',
  version: '1.0.0',
  connections: ['d-matching:read', 'desk:read'],
  steps: [{ id: 'a', kind: 'tool', tool: 'x', access: 'read' }],
})

async function doctor(args: readonly string[], body: (root: string) => void = () => undefined) {
  const root = mkdtempSync(join(tmpdir(), 'baori-doctor-'))
  try {
    mkdirSync(join(root, '.baori/plans'), { recursive: true })
    writeFileSync(join(root, '.baori/connections.json'), JSON.stringify({ format: 1, connections }))
    writeFileSync(join(root, '.baori/plans/ticket.json'), plan)
    for (const name of ['c-unchecked', 'd-matching', 'e-changed']) {
      writePin(root, pinOf(name, { protocol: '2025-06-18', tools: [search] }))
    }
    notePin(root, 'd-matching', 'matching')
    notePin(root, 'e-changed', 'changed')
    notePin(root, 'b-unpinned', 'matching')
    body(root)
    const io = keep(root)
    const code = await doctorCommand(
      { json: args.includes('--json'), fakes: args.includes('--fakes') },
      io,
      { SET_TOKEN: 'fake-key' },
    )
    return { code, lines: io.lines, root }
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

void test('AC-49: doctor lists an mcp connection in each state and an openapi connection with its next action', async () => {
  const { code, lines } = await doctor(['--fakes'])
  assert.equal(code, 0)
  assert.deepEqual(lines.slice(1), [
    '○ grey  a-keyless (mcp, not granted): KEYLESS_TOKEN not set',
    '  Fix: Set KEYLESS_TOKEN in .env or the environment, then run baori doctor again.',
    '○ grey  b-unpinned (mcp, not granted): not pinned yet',
    '  Fix: Run baori build with SET_TOKEN set to pin its tool list, then commit .baori/pinned/b-unpinned.json.',
    '● green  c-unchecked (mcp, not granted): pinned, its server not checked',
    '  Next: Run baori build with SET_TOKEN set to check the pinned list against the server.',
    '● green  d-matching (mcp, granted): pinned and matching',
    '○ grey  desk (openapi, granted): live HTTP calls are not built yet',
    '  Fix: Play desk on fakes with baori dev. Live HTTP calls come in a later version.',
    '○ grey  e-changed (mcp, not granted): its server lists other tools than the pinned list',
    '  Fix: Read the change with baori build, then run baori connections:accept e-changed.',
    '○ grey  f-open (mcp, not granted): not pinned yet',
    '  Fix: Run baori build to pin its tool list, then commit .baori/pinned/f-open.json.',
  ])
})

void test('AC-41: doctor judged for live says live HTTP calls are not built yet for a granted openapi connection', async () => {
  const { code, lines } = await doctor(['--json'])
  assert.equal(code, 1)
  const report = JSON.parse(lines[0] ?? '') as {
    ready: boolean
    connections: { name: string; state: string; missing: string[]; note?: string }[]
  }
  assert.equal(report.ready, false)
  const desk = report.connections.find(({ name }) => name === 'desk')
  assert.deepEqual([desk?.state, desk?.missing], ['grey', ['live HTTP calls are not built yet']])
  const matching = report.connections.find(({ name }) => name === 'd-matching')
  assert.deepEqual([matching?.state, matching?.note], ['green', 'pinned and matching'])
  assert.equal(lines.join('\n').includes('fake-key'), false)
})

void test('a pin that changed on disk since the last build counts as not checked', async () => {
  await doctor([], (root) => {
    assert.equal(pinStateOf(root, 'd-matching'), 'matching')
    writePin(root, pinOf('d-matching', { protocol: '2025-06-18', tools: [search, create] }))
    assert.equal(pinStateOf(root, 'd-matching'), 'unchecked')
    assert.equal(pinStateOf(root, 'b-unpinned'), 'none')
    writeFileSync(join(root, pinStateFile), '[')
    assert.equal(pinStateOf(root, 'e-changed'), 'unchecked')
    writeFileSync(join(root, pinStateFile), 'null')
    assert.equal(pinStateOf(root, 'e-changed'), 'unchecked')
  })
})
