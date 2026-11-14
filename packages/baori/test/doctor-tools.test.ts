import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { builtGuardTools, guardTools, toolsArgs } from '../src/cli/doctor/doctor-tools.js'

const connections = {
  format: 1,
  connections: {
    desk: {
      driver: 'openapi',
      settings: {},
      env: [],
      hosts: ['api.desk.example'],
      server: 'https://api.desk.example',
    },
  },
}
const tool = (digit: string, request: object): object => ({
  connection: 'desk',
  source: 'openapi',
  access: 'read',
  description: 'Reads.',
  input: { type: 'object' },
  output: { type: 'object' },
  hash: `sha256:${digit.repeat(64)}`,
  method: 'GET',
  path: '/t',
  request,
})

void test('AC-39: doctor reads live-callability from the guard answer for the compiled tools', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-doctor-tools-'))
  try {
    mkdirSync(join(root, '.baori'))
    writeFileSync(join(root, '.baori/connections.json'), JSON.stringify(connections))
    const refused = {
      refused: 'its parameter X-Trace is a header, which the guard does not send live',
    }
    const tools = { 'desk/read': tool('0', { body: 'none' }), 'desk/traced': tool('1', refused) }
    writeFileSync(join(root, '.baori/tools.json'), JSON.stringify({ format: 1, tools }))
    const answer = await builtGuardTools(root)
    assert.deepEqual(
      answer.tools.map(({ tool: name, live }) => [name, live]),
      [
        ['desk/read', true],
        ['desk/traced', false],
      ],
    )
    assert.match(answer.tools[1]?.refused ?? '', /X-Trace is a header/u)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('a guard that cannot answer for the tools gives the reason and no tool', () => {
  assert.deepEqual(toolsArgs('/p'), [
    'tools',
    '--connections',
    '/p/.baori/connections.json',
    '--tools',
    '/p/.baori/tools.json',
  ])
  assert.deepEqual(guardTools(tmpdir(), '/usr/bin/false'), {
    tools: [],
    unread: 'it stopped with status 1',
  })
})
