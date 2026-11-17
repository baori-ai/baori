import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  inputOf,
  propertiesOf,
} from '../../../test/connectors/package-support.js'

const { folder, readme, operationOf } = connectorPackage(import.meta.dirname)

const named = (operation) => {
  const code = Object.keys(operation.responses).find((one) => one.startsWith('2'))
  const answer = operation.responses[code].content['application/json'].schema
  return [...inputOf(operation, propertiesOf), ...propertiesOf(answer)]
}

void test('AC-27: one host, form bodies, the account in every path, and the API key as basic auth', () => {
  assert.deepEqual(connector.hosts, ['api.twilio.com'])
  assert.deepEqual(connector.scopes, ['read', 'write'])
  assert.deepEqual(connector.signIn, { kind: 'key', basic: true })
  assert.equal(connector.encoding, 'form')
  assert.equal(connector.accountField, 'AccountSid')
  assert.equal(connector.version, '2010-04-01')
  assert.deepEqual(connector.env, [
    'TWILIO_API_KEY_SID',
    'TWILIO_API_KEY_SECRET',
    'TWILIO_AUTH_TOKEN',
  ])
})

void test('AC-30: two reads and one SMS write that is never sent twice, as Twilio takes no key', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['send-sms', 'write', 'write'],
    ['get-message', 'read', 'read'],
    ['list-messages', 'read', 'read'],
  ])
  assert.deepEqual(connector.tools['send-sms'].idempotency, { accepted: false })
  for (const left of ['lookup-phone-number', 'update-message', 'delete-message', 'make-call']) {
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
  }
})

void test('AC-41: every field of every tool has a data class, and numbers and texts are personal', () => {
  assertFieldsClassed(connector, operationOf, named)
  for (const tool of Object.values(connector.tools)) {
    for (const field of ['to', 'from', 'body']) assert.equal(tool.fields[field], 'personal', field)
  }
  assert.equal(connector.tools['send-sms'].fields.Body, 'personal')
})

void test('AC-21: the webhook is the twilio scheme keyed with the auth token, typed by status', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'twilio',
    secret: 'TWILIO_AUTH_TOKEN',
    deliveryId: { header: 'I-Twilio-Idempotency-Token' },
    account: 'AccountSid',
  })
  assert.deepEqual(events.type, {
    field: 'MessageStatus',
    present: 'message.status',
    absent: 'message.received',
  })
  assert.deepEqual(Object.keys(events.emits), ['message.received', 'message.status'])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    '@twilio-alpha/mcp',
    'https://www.twilio.com/docs/usage/security',
    'https://www.twilio.com/docs/ai/mcp',
    'X-Twilio-Signature',
    'HMAC-SHA1',
    'I-Twilio-Idempotency-Token',
    'Lookup',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is private', () => {
  assertInstallsNothing(folder)
})
