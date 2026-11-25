import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  fieldsOf,
  inputOf,
} from '../../../test/connectors/package-support.js'

const { folder, spec, readme, operationOf } = connectorPackage(import.meta.dirname)

const answerOf = (operation) => {
  const code = Object.keys(operation.responses).find((one) => one.startsWith('2'))
  return fieldsOf(operation.responses[code].content['application/json'].schema)
}

const named = (operation) => [...inputOf(operation), ...answerOf(operation)]

const READ = ['contacts.readonly', 'opportunities.readonly']

void test('AC-41: the one host, the three scopes and the key, with the Version header on every call', () => {
  assert.deepEqual(connector.hosts, ['services.leadconnectorhq.com'])
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://services.leadconnectorhq.com'],
  )
  assert.deepEqual(connector.scopes, [
    'contacts.readonly',
    'contacts.write',
    'opportunities.readonly',
  ])
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.deepEqual(connector.headers, { Version: '2021-07-28' })
  assert.deepEqual(connector.env, ['GOHIGHLEVEL_TOKEN', 'GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY'])
})

void test('AC-41: each tool is read or write with one scope, and no read tool holds a write scope', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['add-tags', 'write', 'contacts.write'],
    ['create-contact', 'write', 'contacts.write'],
    ['create-note', 'write', 'contacts.write'],
    ['get-contact', 'read', 'contacts.readonly'],
    ['get-opportunity', 'read', 'opportunities.readonly'],
    ['search-contacts', 'read', 'contacts.readonly'],
    ['search-opportunities', 'read', 'opportunities.readonly'],
    ['update-contact', 'write', 'contacts.write'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.equal(
      tool.access === 'read',
      tool.scopes.every((scope) => READ.includes(scope)),
    )
  }
  const needed = Object.values(connector.tools).flatMap((tool) => tool.scopes)
  assert.deepEqual(connector.scopes, [...new Set(needed)].sort())
})

void test('AC-41: every field of every tool has a data class, and names, email, phone and notes are personal', () => {
  assertFieldsClassed(connector, operationOf, named)
  const { tools } = connector
  for (const field of ['firstName', 'lastName', 'name', 'email', 'phone', 'companyName']) {
    assert.equal(tools['get-contact'].fields[field], 'personal', field)
  }
  assert.equal(tools['create-note'].fields.body, 'personal')
  assert.equal(tools['search-contacts'].fields.query, 'personal')
})

void test('AC-20: the webhook names ed25519 with the published key, webhookId and the locationId account', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'ed25519',
    secret: 'GOHIGHLEVEL_WEBHOOK_PUBLIC_KEY',
    publicKey:
      '-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEAi2HR1srL4o18O8BRa7gVJY7G7bupbN3H9AwJrHCDiOg=\n-----END PUBLIC KEY-----\n',
    deliveryId: { field: 'webhookId' },
    account: 'locationId',
    registration: {
      checked: '2026-11-17',
      source: 'https://marketplace.gohighlevel.com/docs/webhook/WebhookIntegrationGuide/index.html',
      manual:
        "In the marketplace app's Advanced Settings, Webhooks section, paste this URL against the events below.",
    },
  })
  assert.deepEqual(events.id, { field: 'webhookId' })
  assert.equal(JSON.stringify(connector).includes('X-WH-Signature'), false)
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '16 November 2026',
    'HTTP executor',
    'https://marketplace.gohighlevel.com/docs/webhook/WebhookIntegrationGuide',
    'https://marketplace.gohighlevel.com/docs/other/rate-limits',
    'https://github.com/GoHighLevel/highlevel-api-docs',
    'Unconfirmed',
    'webhookId',
    'JSON.stringify',
    'Private Integration',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})
