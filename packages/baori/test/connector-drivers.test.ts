import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connection } from '@baori/contract'

import { connectionHealth } from '../src/connections/health.js'
import { drivers } from '../src/connections/drivers.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { connectionsFile, within } from './config-support.js'
import { refuses } from './__fixtures__/compile.js'

const compiled = (
  body: string,
  files: Readonly<Record<string, string>> = {},
): Promise<Record<string, Connection>> =>
  within({ 'config/connections.ts': connectionsFile(body), ...files }, async (root) => {
    const { connections } = await runConfig(root)
    return connections.connections
  })

const tracker = (settings: string): string => `{ tracker: { driver: 'mcp', ${settings} } }`
const HTTPS = `url: 'https://mcp.tracker.example/mcp'`

void test('FR-1: mcp and openapi sit in the one driver registry beside http and fakes', () => {
  assert.deepEqual([...drivers.keys()].slice(0, 4), ['fakes', 'http', 'mcp', 'openapi'])
})

void test('an mcp connection compiles its address, its key name and the host of its address', async () => {
  const all = await compiled(tracker(`${HTTPS}, token: env('TRACKER_TOKEN'), read: ['search']`))
  assert.deepEqual(all.tracker, {
    driver: 'mcp',
    settings: { read: ['search'], url: 'https://mcp.tracker.example/mcp' },
    env: [{ setting: 'token', key: 'TRACKER_TOKEN', fallback: false }],
    hosts: ['mcp.tracker.example'],
  })
})

void test('the host of an mcp address joins the hosts line', async () => {
  const all = await compiled(tracker(`${HTTPS}, hosts: ['files.tracker.example']`))
  assert.deepEqual(all.tracker?.hosts, ['files.tracker.example', 'mcp.tracker.example'])
})

void test('AC-14: an mcp address that is http is refused with a sentence naming the connection', async () => {
  const message = await refuses(
    compiled(tracker(`url: 'http://mcp.tracker.example/mcp'`)),
    'connection-insecure-address',
  )
  assert.equal(
    message,
    'Connection tracker in config/connections.ts has a url that is not https, so its key would ' +
      'travel in the clear. Use an https address; http is allowed for localhost only.',
  )
})

void test('AC-14: an http address on a loopback host builds', async () => {
  for (const host of ['localhost:4010', '127.0.0.1:4010']) {
    const all = await compiled(tracker(`url: 'http://${host}/mcp'`))
    assert.deepEqual(all.tracker?.hosts, [host.split(':')[0]])
  }
})

void test('an mcp address that is missing, unreadable or read through env() is refused', async () => {
  for (const url of ['', `url: 'not an address'`, `url: env('TRACKER_URL')`, 'url: 7']) {
    const message = await refuses(compiled(tracker(url)), 'connection-bad-address')
    assert.match(message, /^Connection tracker in config\/connections\.ts needs url/)
  }
})

void test('an mcp token or a credential header given as a plain value is refused', async () => {
  for (const secret of [`token: 'fake-key'`, `headers: { 'x-api-key': 'fake-key' }`]) {
    const message = await refuses(
      compiled(tracker(`${HTTPS}, ${secret}`)),
      'connection-bad-setting',
    )
    assert.doesNotMatch(message, /fake-key/)
  }
})

void test('an openapi connection compiles its spec, exclude and rename, with its hosts line and the hosts of its servers', async () => {
  const files = {
    'specs/desk.json': '{"openapi":"3.1.0","paths":{}}',
    'specs/bare.yaml':
      'openapi: 3.0.3\nservers:\n  - url: https://api.bare.example/v1\npaths: {}\n',
  }
  const all = await compiled(
    `{
    desk: { driver: 'openapi', spec: 'specs/desk.json', exclude: ['deleteTicket'],
      rename: { getTicket: 'read-ticket' }, hosts: ['api.desk.example'] },
    bare: { driver: 'openapi', spec: 'specs/bare.yaml' },
  }`,
    files,
  )
  assert.deepEqual(all.desk?.settings, {
    exclude: ['deleteTicket'],
    rename: { getTicket: 'read-ticket' },
    spec: 'specs/desk.json',
  })
  assert.deepEqual(all.desk.hosts, ['api.desk.example'])
  assert.deepEqual(all.bare?.hosts, ['api.bare.example'])
})

void test('a setting another driver takes is refused on mcp and on openapi', async () => {
  const cases = [tracker(`${HTTPS}, spec: 'x.json'`), `{ desk: { driver: 'openapi', read: [] } }`]
  for (const body of cases) await refuses(compiled(body), 'connection-bad-setting')
})

void test('an unknown driver names the built-in drivers that exist', async () => {
  const message = await refuses(compiled(`{ s3: { driver: 's3' } }`), 'connection-unknown-driver')
  assert.match(
    message,
    /the built-in drivers are agent, baori, fakes, http, mcp, mysql, openapi, otlp, postgres and webhook\.$/,
  )
})

void test('doctor names the drivers that exist for a connection whose driver is not known', () => {
  const connections = { s3: { driver: 's3', settings: {}, env: [] } }
  const [health] = connectionHealth(
    { format: 1, connections },
    { granted: new Set(), present: new Set() },
  )
  assert.equal(
    health?.fix,
    'Use one of the drivers agent, baori, fakes, http, mcp, mysql, openapi, otlp, postgres and webhook for s3 in config/connections.ts, ' +
      'then run baori build.',
  )
})

void test('an openapi connection with no hosts yet is ready, its tools listed by the guard', () => {
  const connections = { desk: { driver: 'openapi', settings: {}, env: [], hosts: [] } }
  const [health] = connectionHealth(
    { format: 1, connections },
    { granted: new Set(), present: new Set() },
  )
  assert.deepEqual(health?.missing, [])
})
