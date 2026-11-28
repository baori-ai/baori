import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connections, ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { operationHosts, operationServer } from '../src/connectors/package/package-server.js'
import { packageTools, toolsOfPackage } from '../src/connectors/package/package-tools.js'
import { connectorPackages } from '../src/connectors/package/registry.js'
import { connectionsFile, within } from './config-support.js'

const NAME = '@baori/connector-google-workspace'
const folder = join(import.meta.dirname, '..', '..', 'connector-google-workspace')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')
const block = (JSON.parse(own('package.json')) as { baori: ConnectorMetadata }).baori
const signIn = `clientId: env('GOOGLE_WORKSPACE_CLIENT_ID'), clientSecret: env('GOOGLE_WORKSPACE_CLIENT_SECRET')`

const project = (manifest: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'mail', dependencies: { [NAME]: '*' } }),
  [`node_modules/${NAME}/package.json`]: manifest,
  [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
  [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  'config/connections.ts': connectionsFile(
    `{ workspace: { driver: 'google-workspace', ${signIn} } }`,
  ),
})

const compiled = async (root: string): Promise<Map<string, ConnectorTool>> => {
  const connections: Connections = (await runConfig(root)).connections
  return new Map(packageTools(connections, connectorPackages(root)))
}

void test('FR-7: a Gmail tool is called at its own declared server and a Calendar tool at the connection server', () =>
  within(project(own('package.json')), async (root) => {
    const tools = await compiled(root)
    assert.equal(tools.size, 5)
    for (const name of ['search-messages', 'read-message', 'send-message']) {
      assert.equal(tools.get(`workspace/${name}`)?.request?.server, 'https://gmail.googleapis.com')
    }
    assert.equal(tools.get('workspace/list-events')?.request?.server, undefined)
    assert.deepEqual(tools.get('workspace/send-message')?.request?.message, {
      kind: 'compose',
      field: 'raw',
      sender: {
        address: 'https://gmail.googleapis.com/gmail/v1/users/me/profile',
        field: 'emailAddress',
      },
    })
    assert.deepEqual(tools.get('workspace/create-event')?.request?.idempotency, {
      field: 'id',
      alphabet: 'base32hex',
      duplicate: 409,
    })
  }))

void test('FR-7: an operation server whose host the package does not declare stops the build', () => {
  const narrowed = { ...block, hosts: ['oauth2.googleapis.com', 'www.googleapis.com'] }
  const manifest = JSON.stringify({ ...JSON.parse(own('package.json')), baori: narrowed })
  return within(project(manifest), async (root) => {
    await assert.rejects(compiled(root), /names the server https:\/\/gmail\.googleapis\.com/u)
  })
})

void test('FR-7: a message sender that is not a GET on its own server stops the build', () => {
  const tools = {
    ...block.tools,
    'send-message': {
      ...block.tools['send-message'],
      message: { kind: 'compose', field: 'raw', sender: { operation: 'listEvents', field: 'x' } },
    },
  }
  const manifest = JSON.stringify({
    ...JSON.parse(own('package.json')),
    baori: { ...block, tools },
  })
  return within(project(manifest), async (root) => {
    await assert.rejects(compiled(root), /message sender names the operation listEvents/u)
  })
})

void test('FR-7: only an https server names an operation host', () => {
  assert.equal(operationServer([{ url: 'http://gmail.googleapis.com' }]), undefined)
  assert.equal(operationServer('none'), undefined)
  assert.equal(operationServer([{}]), undefined)
  assert.deepEqual(
    operationHosts([
      { shown: 'a', name: 'a', method: 'GET', path: '/', shared: [], body: {}, servers: undefined },
    ]),
    [],
  )
})

void test('AC-4: the Go live proofs run the five tools exactly as the build makes them', () => {
  const proofs = join(folder, '..', '..', 'runtime', 'internal', 'connector', 'testdata')
  const held = JSON.parse(readFileSync(join(proofs, 'google-workspace-tools.json'), 'utf8')) as {
    tools: Record<string, ConnectorTool>
  }
  const built = toolsOfPackage('workspace', { name: NAME, folder, block })
  assert.deepEqual(held.tools, Object.fromEntries(built))
})

void test('AC-5: the calendar fixture package is gone and the demo project runs on the real package', () => {
  const demo = join(
    folder,
    '..',
    '..',
    'examples',
    'acme-shop',
    'agents',
    'tests',
    'support',
    'fixtures',
    'calendar',
  )
  assert.equal(existsSync(join(demo, 'connector')), false)
  const manifest = JSON.parse(readFileSync(join(demo, 'package.json'), 'utf8')) as {
    dependencies: Record<string, string>
  }
  assert.deepEqual(Object.keys(manifest.dependencies).sort(), [NAME, 'baori'])
  const config = readFileSync(join(demo, 'config', 'connections.ts'), 'utf8')
  assert.match(config, /driver: 'google-workspace'/u)
  assert.match(config, /env\('GOOGLE_WORKSPACE_CLIENT_ID'\)/u)
})
