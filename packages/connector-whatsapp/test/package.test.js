import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as support from '../../../test/connectors/package-support.js'
import { connector } from '../index.js'

const { inputOf, propertiesOf } = support
const { folder, readme, operationOf } = support.connectorPackage(import.meta.dirname)

const named = (operation) => [
  ...inputOf(operation, propertiesOf),
  ...propertiesOf(operation.responses[200].content['application/json'].schema),
]

void test('AC-27: one host, JSON bodies, the number in every path, and the system user token as a key', () => {
  assert.deepEqual(connector.hosts, ['graph.facebook.com'])
  assert.deepEqual(connector.scopes, ['whatsapp_business_messaging'])
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.equal(connector.encoding, 'json')
  assert.equal(connector.accountField, 'phone_number_id')
  assert.equal(connector.version, 'v26.0')
  assert.deepEqual(connector.env, [
    'WHATSAPP_ACCESS_TOKEN',
    'WHATSAPP_APP_SECRET',
    'WHATSAPP_VERIFY_TOKEN',
  ])
})

void test('AC-30: three writes on the one messages call, each never sent twice, as Meta takes no key', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.operation,
    tool.access,
    tool.scopes.join(' '),
    tool.required.join(' '),
  ])
  assert.deepEqual(declared, [
    ['send-text', 'send-message', 'write', 'whatsapp_business_messaging', 'to type text'],
    ['send-template', 'send-message', 'write', 'whatsapp_business_messaging', 'to type template'],
    ['mark-read', 'send-message', 'write', 'whatsapp_business_messaging', 'status message_id'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.deepEqual(tool.idempotency, { accepted: false })
  }
  for (const left of ['get-media-url', 'list-templates', 'create-template', 'send-media']) {
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
  }
})

void test('AC-41: every field of every tool has a data class, and numbers and texts are personal', () => {
  support.assertFieldsClassed(connector, operationOf, named)
  for (const tool of Object.values(connector.tools)) {
    for (const field of ['to', 'text', 'body', 'parameters', 'wa_id', 'input']) {
      assert.equal(tool.fields[field], 'personal', field)
    }
  }
})

void test('AC-21: the webhook is hmac-sha256 over the raw body keyed with the app secret, events nested', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'hmac-sha256',
    secret: 'WHATSAPP_APP_SECRET',
    signatureHeader: 'X-Hub-Signature-256',
    encoding: 'hex',
    prefix: 'sha256=',
    timestamp: false,
    deliveryId: { field: 'id', with: 'status' },
    account: 'metadata.phone_number_id',
    items: {
      path: ['entry', 'changes', 'value'],
      lists: ['messages', 'statuses'],
      keep: ['metadata', 'contacts'],
    },
    verifyToken: 'WHATSAPP_VERIFY_TOKEN',
  })
  assert.deepEqual(events.type, {
    field: 'status',
    present: 'message.status',
    absent: 'message.received',
  })
  assert.deepEqual(events.id, { field: 'id', with: 'status' })
  assert.deepEqual(Object.keys(events.emits), ['message.received', 'message.status'])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'v26.0',
    'https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/create-webhook-endpoint',
    'https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/send-messages',
    'X-Hub-Signature-256',
    'hub.verify_token',
    '24-hour',
    '130429',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is private', () => {
  support.assertInstallsNothing(folder)
})
