import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connection } from '@baori/contract'

import { doctorCommand } from '../src/cli/doctor/doctor-command.js'
import type { ToolsAnswer } from '../src/cli/doctor/doctor-tools.js'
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

const refusedSentence =
  'the guard cannot call this tool live: tool desk/upload of connection desk: its body is ' +
  'multipart/form-data, which the guard does not send live'
const answer: ToolsAnswer = {
  tools: [
    { tool: 'desk/get-ticket', live: true, hosts: ['a.example'] },
    { tool: 'desk/upload', live: false, refused: refusedSentence },
    { tool: 'other/read', live: true, hosts: ['b.example'] },
  ],
}

async function doctor(
  args: readonly string[],
  body: (root: string) => void = () => undefined,
  readTools?: (root: string) => Promise<ToolsAnswer>,
) {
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
      {
        json: args.includes('--json'),
        fakes: args.includes('--fakes'),
        ...(readTools && { readTools }),
      },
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
    '● green  desk (openapi, granted): ready, and baori doctor lists which of its tools a live run calls',
    '○ grey  e-changed (mcp, not granted): its server lists other tools than the pinned list',
    '  Fix: Read the change with baori build, then run baori connections:accept e-changed.',
    '○ grey  f-open (mcp, not granted): not pinned yet',
    '  Fix: Run baori build to pin its tool list, then commit .baori/pinned/f-open.json.',
  ])
})

void test('AC-39: doctor judged for live lists each granted tool as the guard answers it', async () => {
  const asked: string[] = []
  const readTools = (root: string): Promise<ToolsAnswer> => {
    asked.push(root)
    return Promise.resolve(answer)
  }
  const { code, lines, root } = await doctor([], () => undefined, readTools)
  assert.equal(code, 0)
  assert.deepEqual(asked, [root])
  assert.deepEqual(lines.slice(-3), [
    'Tools, as the guard calls them in a live run:',
    '● live-callable  desk/get-ticket (reaches a.example)',
    `○ not live-callable  desk/upload: ${refusedSentence}`,
  ])
  assert.equal(lines.join('\n').includes('fake-key'), false)
})

void test('AC-24: doctor json carries the refusal sentence of a tool the guard does not call live', async () => {
  const { lines } = await doctor(
    ['--json'],
    () => undefined,
    () => Promise.resolve(answer),
  )
  const report = JSON.parse(lines[0] ?? '') as { ready: boolean; tools: ToolsAnswer }
  assert.equal(report.ready, true)
  assert.deepEqual(
    report.tools.tools.map(({ tool }) => tool),
    ['desk/get-ticket', 'desk/upload'],
  )
  assert.equal(report.tools.tools[1]?.refused, refusedSentence)
})

void test('doctor says when the guard could not answer for the tools, and asks nothing on fakes', async () => {
  const unread = { tools: [], unread: 'guard tools: reading tools.json failed' }
  const { lines } = await doctor(
    [],
    () => undefined,
    () => Promise.resolve(unread),
  )
  assert.deepEqual(lines.slice(-2), [
    'Tools, as the guard calls them in a live run:',
    '○ not read  guard tools could not say: guard tools: reading tools.json failed',
  ])
  const fakes = await doctor(
    ['--fakes'],
    () => undefined,
    () => Promise.reject(new Error('asked')),
  )
  assert.equal(fakes.code, 0)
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
