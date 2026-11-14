import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { parse as parseYaml } from 'yaml'
import {
  checkConnections,
  checkManifest,
  checkPlan,
  connectionsFormat,
  explain,
  schemaIds,
  schemas,
} from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const examples = join(here, '..', 'examples')
const compiled = (): Record<string, unknown> =>
  JSON.parse(readFileSync(join(examples, 'connections', 'connections.json'), 'utf8')) as Record<
    string,
    unknown
  >
const manifest = (): Record<string, unknown> =>
  parseYaml(readFileSync(join(examples, 'refund', 'agent.yaml'), 'utf8')) as Record<string, unknown>
const plan = (): Record<string, unknown> =>
  JSON.parse(readFileSync(join(examples, 'refund', 'plan.json'), 'utf8')) as Record<string, unknown>

void test('AC-23: the example connections file passes checkConnections at the current format', () => {
  const result = checkConnections(compiled())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(compiled().format, connectionsFormat)
  assert.equal(schemaIds.connections, (schemas.connections as { $id: string }).$id)
})

void test('AC-23: a connections file of another format or with an unknown field is refused', () => {
  assert.equal(checkConnections({ ...compiled(), format: 2 }).ok, false)
  assert.equal(checkConnections({ ...compiled(), secrets: {} }).ok, false)
})

void test('AC-23: an env key entry holding a value is refused, so no value has a place', () => {
  const broken = compiled()
  const carrier = (broken.connections as Record<string, Record<string, unknown>>).carrier ?? {}
  carrier.env = [{ setting: 'token', key: 'CARRIER_TOKEN', fallback: false, value: 'x' }]
  assert.equal(checkConnections(broken).ok, false)
})

void test('AC-23: agent.yaml grants connections as name:read or name:write and nothing else', () => {
  assert.ok(checkManifest(manifest()).ok)
  assert.deepEqual(manifest().connections, ['shop:read', 'payments:write', 'anthropic:read'])
  assert.equal(checkManifest({ ...manifest(), connections: ['shop'] }).ok, false)
  assert.equal(checkManifest({ ...manifest(), connections: ['shop:admin'] }).ok, false)
  assert.equal(checkManifest({ ...manifest(), connections: ['shop:read', 'shop:read'] }).ok, false)
})

void test('AC-23: a plan carries grants at the top and a connection on a tool step', () => {
  const steps = [
    { id: 'a', kind: 'tool', tool: 'lookup-order', access: 'read', connection: 'shop' },
  ]
  const granted = { ...plan(), connections: ['shop:read'], steps }
  const result = checkPlan(granted)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(checkPlan({ ...granted, connections: ['Shop:read'] }).ok, false)
})

void test('AC-56: the example holds an mcp and an openapi connection with hosts and no value', () => {
  const all = compiled().connections as Record<string, { driver: string; hosts?: string[] }>
  assert.equal(all.tracker?.driver, 'mcp')
  assert.deepEqual(all.tracker.hosts, ['mcp.tracker.example'])
  assert.equal(all.desk?.driver, 'openapi')
  assert.deepEqual(all.desk.hosts, ['api.desk.example'])
  assert.equal(JSON.stringify(all).includes('fake-key'), false)
})

void test('AC-56: an mcp connection holding its token as a setting value is still a plain setting', () => {
  const broken = compiled()
  const tracker = (broken.connections as Record<string, Record<string, unknown>>).tracker ?? {}
  tracker.token = 'fake-key'
  assert.equal(checkConnections(broken).ok, false)
})

void test('AC-19: a compiled signing object holds names only and refuses a value-like field', () => {
  const document = compiled()
  assert.equal(checkConnections(document).ok, true)
  const connections = document.connections as Record<string, Record<string, unknown>>
  const hooks = connections.hooks ?? {}
  const leaked = {
    ...document,
    connections: {
      ...connections,
      hooks: { ...hooks, signing: { ...(hooks.signing as object), value: 'x' } },
    },
  }
  assert.equal(checkConnections(leaked).ok, false)
})

void test('AC-40: a connection may declare a server and a bounded live policy, and nothing past its bounds', () => {
  const withConnection = (change: Record<string, unknown>): Record<string, unknown> => {
    const doc = compiled() as { connections: Record<string, Record<string, unknown>> }
    const [name, first] = Object.entries(doc.connections)[0] ?? ['', {}]
    return { ...doc, connections: { ...doc.connections, [name]: { ...first, ...change } } }
  }
  const live = {
    timeout: '45s',
    retries: 3,
    maxAnswer: 2048,
    ports: [443, 8443],
    idempotencyHeader: 'Idem',
  }
  const ok = checkConnections(withConnection({ server: 'https://api.example.com/v1', live }))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  const bad = [
    { server: 'http://api.example.com' },
    { server: 'https://user@api.example.com' },
    { live: { retries: 6 } },
    { live: { ports: [0] } },
    { live: { ports: [65536] } },
    { live: { timeout: 30 } },
    { live: { loopback: true } },
  ]
  for (const change of bad) {
    assert.equal(checkConnections(withConnection(change)).ok, false, JSON.stringify(change))
  }
})
