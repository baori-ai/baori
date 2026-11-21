import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectionsFormat, type Connection, type Connections } from '@baori/contract'

import { agentTools } from '../src/connectors/agent/agent-tools.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { connectionsFile, within } from './config-support.js'

const compiled = (body: string): Promise<Record<string, Connection>> =>
  within({ 'config/connections.ts': connectionsFile(body) }, async (root) => {
    const { connections } = await runConfig(root)
    return connections.connections
  })

const table = (settings: Connection['settings']): Connections => ({
  format: connectionsFormat,
  connections: { desk: { driver: 'agent', settings, env: [], hosts: ['desk.example'] } },
})

const DESK = `{ desk: { driver: 'agent', url: 'https://desk.example', environment: 'desk-production', entries: ['refund', 'cancel'] } }`

// @obligation AC-97
void test('AC-97: an agent connection compiles its https address host and one write tool per entry', async () => {
  const all = await compiled(DESK)
  assert.deepEqual(all.desk, {
    driver: 'agent',
    settings: {
      entries: ['refund', 'cancel'],
      environment: 'desk-production',
      url: 'https://desk.example',
    },
    env: [],
    hosts: ['desk.example'],
  })
  const tools = agentTools({ format: connectionsFormat, connections: all })
  assert.deepEqual(
    tools.map(([name]) => name),
    ['desk/cancel', 'desk/refund'],
  )
  const entry = tools.find(([name]) => name === 'desk/refund')
  assert.ok(entry !== undefined)
  const [, refund] = entry
  assert.equal(refund.source, 'openapi')
  assert.equal(refund.access, 'write')
  assert.equal(refund.method, 'POST')
  assert.equal(refund.path, '/peers/refund')
  assert.match(refund.hash, /^sha256:[0-9a-f]{64}$/u)
})

// @obligation AC-93
void test('AC-93: an agent connection with no environment, no entries or a bad entry stops the build', () => {
  assert.throws(() => agentTools(table({ entries: ['refund'] })), /needs environment/u)
  assert.throws(
    () => agentTools(table({ environment: 'desk-production', entries: [] })),
    /needs entries/u,
  )
  assert.throws(
    () => agentTools(table({ environment: 'desk-production', entries: ['Bad Entry'] })),
    /names the entry Bad Entry/u,
  )
  assert.deepEqual(
    agentTools({
      format: connectionsFormat,
      connections: { files: { driver: 'http', settings: {}, env: [], hosts: ['a.example'] } },
    }),
    [],
  )
})

void test('an agent connection reaches its callee over https only', async () => {
  await assert.rejects(
    compiled(
      `{ desk: { driver: 'agent', url: 'http://desk.example', environment: 'desk-production', entries: ['refund'] } }`,
    ),
    /https/u,
  )
})
