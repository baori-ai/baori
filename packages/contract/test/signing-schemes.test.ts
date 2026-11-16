import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnections, checkConnector, checkEntries, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const read = (name: string): Doc =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'connectors', name), 'utf8')) as Doc
const account = (): Doc => read('connector-account.json')
const webhook = (): Doc => account().webhook as Doc
const SCHEMES = ['stripe', 'slack', 'hmac-sha256', 'hubspot-v3']
const CHANNEL_SCHEMES = ['teams']
const signed = (signing: Doc): Doc => ({
  format: 1,
  connections: {
    crm: {
      driver: 'crm',
      settings: {},
      env: [{ setting: 'clientSecret', key: 'CRM_CLIENT_SECRET', fallback: false }],
      hosts: ['api.crm.example'],
      signing,
    },
  },
})
const routed = (signing: Doc): Doc => ({
  entries: 1,
  routes: [
    {
      kind: 'webhook',
      source: 'crm',
      address: '/webhooks/crm',
      agent: 'lead',
      file: 'entries/agents.ts',
      auth: { kind: 'signature', connection: 'crm' },
      public: false,
      signing,
    },
  ],
})
const signing = (scheme: string, more: Doc = {}): Doc => ({
  scheme,
  secret: 'CRM_CLIENT_SECRET',
  deliveryId: { field: 'eventId' },
  ...more,
})

void test('AC-35: the connector-account example declares hubspot-v3 with an account field and validates', () => {
  const result = checkConnector(account())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('AC-35: every existing scheme value is accepted as before, and an unknown one is refused', () => {
  for (const scheme of SCHEMES) {
    const result = checkConnector({ ...account(), webhook: { ...webhook(), signing: scheme } })
    assert.ok(result.ok, result.ok ? scheme : explain(result.problems))
    assert.ok(checkConnections(signed(signing(scheme))).ok, scheme)
    const route = signing(scheme, { connection: 'crm', tolerance: 300 })
    const entries = checkEntries(routed(route))
    assert.ok(entries.ok, entries.ok ? '' : explain(entries.problems))
  }
  for (const scheme of CHANNEL_SCHEMES) {
    const result = checkConnector({ ...account(), webhook: { ...webhook(), signing: scheme } })
    assert.ok(result.ok, result.ok ? scheme : explain(result.problems))
    assert.ok(checkConnections(signed(signing(scheme))).ok, scheme)
    assert.equal(
      checkEntries(routed(signing(scheme, { connection: 'crm', tolerance: 300 }))).ok,
      false,
    )
  }
  const unknown = { ...account(), webhook: { ...webhook(), signing: 'hubspot-v2' } }
  assert.equal(checkConnector(unknown).ok, false)
  assert.equal(checkConnections(signed(signing('hubspot-v1'))).ok, false)
})

void test('AC-35: a connection and a route hold the account field and id, and refuse a malformed one', () => {
  const held = { account: { field: 'portalId', id: '12345678' } }
  assert.ok(checkConnections(signed(signing('hubspot-v3', held))).ok)
  const route = signing('hubspot-v3', { connection: 'crm', tolerance: 300, ...held })
  assert.ok(checkEntries(routed(route)).ok)
  for (const bad of [
    { field: 'portalId' },
    { field: 'portal id', id: '1' },
    { field: 'p', id: '' },
  ]) {
    assert.equal(checkConnections(signed(signing('hubspot-v3', { account: bad }))).ok, false)
  }
  const field = { ...account(), webhook: { ...webhook(), account: 'portal.id' } }
  assert.equal(checkConnector(field).ok, false)
})

const sha1Options = {
  signatureHeader: 'X-Hub-Signature',
  encoding: 'hex',
  algorithm: 'sha1',
  prefix: 'sha1=',
  timestamp: false,
}

void test('AC-21: hmac-sha256 takes algorithm, prefix and timestamp options in a package, a connection and a route', () => {
  const declared = { ...webhook(), signing: 'hmac-sha256', ...sha1Options }
  const result = checkConnector({ ...account(), webhook: declared })
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.ok(checkConnections(signed(signing('hmac-sha256', sha1Options))).ok)
  const route = { connection: 'crm', tolerance: 300, ...sha1Options }
  assert.ok(checkEntries(routed(signing('hmac-sha256', route))).ok)
})

void test('AC-21: the options belong to hmac-sha256 only, and no algorithm but sha256 or sha1 is named', () => {
  const github = { ...webhook(), signing: 'github', algorithm: 'sha1' }
  assert.equal(checkConnector({ ...account(), webhook: github }).ok, false)
  const md5 = { ...webhook(), signing: 'hmac-sha256', algorithm: 'md5' }
  assert.equal(checkConnector({ ...account(), webhook: md5 }).ok, false)
  assert.equal(checkConnections(signed(signing('hmac-sha256', { algorithm: 'md5' }))).ok, false)
})
