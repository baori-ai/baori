import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import * as support from '../../../test/connectors/package-support.js'

const airtable = support.connectorPackage(import.meta.dirname)
const { readme } = airtable

const successOf = (operation) => {
  const [, answer] = Object.entries(operation.responses).find(([code]) => /^2/u.test(code))
  return answer.content['application/json'].schema
}
const fieldsNamedBy = (operation) =>
  support
    .inputOf(operation, support.propertiesOf)
    .concat(support.propertiesOf(successOf(operation)))

void test('AC-24: one host, JSON bodies, and the personal access token sent as a bearer token', () => {
  assert.deepEqual(connector.hosts, ['api.airtable.com'])
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.equal(connector.encoding, 'json')
  assert.equal(connector.version, 'v0')
  assert.deepEqual(connector.env, ['AIRTABLE_TOKEN', 'AIRTABLE_WEBHOOK_MAC_SECRET'])
  assert.deepEqual(connector.scopes, [
    'data.records:read',
    'data.records:write',
    'schema.bases:read',
    'webhook:manage',
  ])
})

void test('AC-41: each tool is read or write on the one Airtable scope its endpoint needs, and nothing deletes', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['list-records', 'read', 'data.records:read'],
    ['get-record', 'read', 'data.records:read'],
    ['create-records', 'write', 'data.records:write'],
    ['update-records', 'write', 'data.records:write'],
    ['list-bases', 'read', 'schema.bases:read'],
    ['get-base-schema', 'read', 'schema.bases:read'],
    ['list-webhook-payloads', 'read', 'webhook:manage'],
  ])
  for (const [name, tool] of Object.entries(connector.tools)) {
    assert.equal(tool.operation, name)
    if (tool.access === 'write') assert.deepEqual(tool.idempotency, { accepted: false }, name)
  }
  for (const left of [
    'delete-records',
    'delete-record',
    'create-webhook',
    'delete-webhook',
    'create-field',
  ])
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
})

void test('AC-41: every field of every tool has a data class, and cells, formulas and people are personal', () => {
  support.assertFieldsClassed(connector, airtable.operationOf, fieldsNamedBy)
  const { tools } = connector
  for (const tool of ['list-records', 'get-record', 'create-records', 'update-records'])
    assert.equal(tools[tool].fields.fields, 'personal', tool)
  assert.equal(tools['list-records'].fields.filterByFormula, 'personal')
  for (const field of ['payloads', 'changedTablesById', 'email', 'name'])
    assert.equal(tools['list-webhook-payloads'].fields[field], 'personal', field)
  assert.equal(tools['get-base-schema'].fields.name, 'internal')
})

void test('AC-20: the ping is signed hex HMAC-SHA256 after hmac-sha256= over the body alone, keyed with the decoded MAC secret', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'hmac-sha256',
    secret: 'AIRTABLE_WEBHOOK_MAC_SECRET',
    signatureHeader: 'X-Airtable-Content-MAC',
    encoding: 'hex',
    prefix: 'hmac-sha256=',
    timestamp: false,
    secretEncoding: 'base64',
    deliveryId: { field: 'timestamp' },
    account: 'base.id',
    registration: {
      checked: '2026-11-17',
      source: 'https://airtable.com/developers/web/api/create-a-webhook',
      manual:
        "Create the base's webhook with this notification URL, and set the MAC secret it returns as the connection's signing secret.",
    },
  })
  assert.deepEqual(events.type, { field: 'webhook', present: 'webhook.ping' })
  assert.deepEqual(events.id, { field: 'timestamp' })
  assert.deepEqual(events.occurredAt, { field: 'timestamp', unit: 'iso' })
  assert.deepEqual(Object.keys(events.emits), ['webhook.ping'])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'MCP server',
    'https://airtable.com/developers/agents/mcp/getting-started',
    'https://support.airtable.com/articles/9897799762-using-the-airtable-mcp-server',
    'https://airtable.com/developers/web/api/scopes',
    'https://airtable.com/developers/web/api/rate-limits',
    'https://airtable.com/developers/web/api/webhooks-overview',
    'https://airtable.com/developers/web/api/list-webhook-payloads',
    'X-Airtable-Content-MAC',
    'filterByFormula',
    'delete',
    '## Install',
    'npm install',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  support.assertInstallsNothing(airtable.folder)
})
