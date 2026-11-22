import assert from 'node:assert/strict'
import { test } from 'node:test'

import { refuses } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { drivers } from '../src/connections/drivers.js'

void test('the built-in registry holds http with hosts and fakes with no settings', () => {
  assert.deepEqual(
    [...drivers.keys()],
    ['fakes', 'http', 'mcp', 'openapi', 'webhook', 'agent', 'otlp', 'postgres', 'mysql', 'baori'],
  )
  assert.equal(drivers.get('http')?.hosts, true)
  assert.deepEqual(drivers.get('fakes')?.accepts, [])
})

void test('AC-16: an unknown driver names @baori/<driver> and never imports the package', async () => {
  const files = {
    'config/connections.ts': connectionsFile(`{ s3: { driver: 's3' } }`),
    'node_modules/@baori/s3/package.json':
      '{ "name": "@baori/s3", "type": "module", "main": "index.js" }',
    'node_modules/@baori/s3/index.js': `throw new Error('the package was imported')\n`,
  }
  const message = await refuses(
    within(files, (root) => runConfig(root)),
    'connection-unknown-driver',
  )
  assert.match(message, /@baori\/s3/)
  assert.doesNotMatch(message, /imported/)
})

void test('an http host list is normalised for case, a trailing dot and a default port', async () => {
  const body = `{ api: { driver: 'http', hosts: ['API.Example.com.', 'api.example.com:443', 'b.example:80'] } }`
  const { connections } = await within(
    { 'config/connections.ts': connectionsFile(body) },
    runConfig,
  )
  assert.deepEqual(connections.connections.api?.hosts, ['api.example.com', 'b.example'])
})

void test('hosts read through env() are refused, so the hosts stay in the compiled file', async () => {
  const body = `{ api: { driver: 'http', hosts: env('API_HOSTS') } }`
  await refuses(
    within({ 'config/connections.ts': connectionsFile(body) }, runConfig),
    'connection-bad-setting',
  )
})

void test('a host that is not a string is refused', async () => {
  const body = `{ api: { driver: 'http', hosts: [7] } }`
  await refuses(
    within({ 'config/connections.ts': connectionsFile(body) }, runConfig),
    'connection-bad-host',
  )
})

void test('a list setting keeps its plain items and names the env reads inside it', async () => {
  const body = `{ api: { driver: 'http', hosts: ['a.example'], headers: ['x', env('LIST_KEY')] } }`
  const { connections } = await within(
    { 'config/connections.ts': connectionsFile(body) },
    runConfig,
  )
  assert.deepEqual(connections.connections.api?.settings, { headers: ['x'] })
  assert.deepEqual(connections.connections.api.env, [
    { setting: 'headers.1', key: 'LIST_KEY', fallback: false },
  ])
})
