import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as support from '../../../test/connectors/package-support.js'
import { connector } from '../index.js'

const { folder, readme, operationOf } = support.connectorPackage(import.meta.dirname)
const answerOf = (operation) => operation.responses[200].content['application/json'].schema
const named = (operation) => [
  ...support.inputOf(operation, support.propertiesOf),
  ...support.propertiesOf(answerOf(operation)),
]

void test('AC-24: one host, JSON bodies, and the bot token put in the address after bot', () => {
  assert.deepEqual(connector.hosts, ['api.telegram.org'])
  assert.deepEqual(connector.scopes, ['read', 'write'])
  assert.deepEqual(connector.signIn, { kind: 'key', path: true, prefix: 'bot' })
  assert.equal(connector.encoding, 'json')
  assert.equal(connector.version, '10.4')
  assert.deepEqual(connector.env, ['TELEGRAM_BOT_TOKEN', 'TELEGRAM_WEBHOOK_SECRET'])
})

void test('AC-41: a send is a write never sent twice and a chat read is a read, each on its own scope', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.operation,
    tool.access,
    tool.scopes.join(' '),
    tool.idempotency,
  ])
  assert.deepEqual(declared, [
    ['send-message', 'send-message', 'write', 'write', { accepted: false }],
    ['get-chat', 'get-chat', 'read', 'read', undefined],
  ])
  for (const left of [
    'get-updates',
    'set-webhook',
    'send-photo',
    'delete-message',
    'ban-chat-member',
  ])
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
})

void test('AC-41: every field of every tool has a data class, and texts and names are personal', () => {
  support.assertFieldsClassed(connector, operationOf, named)
  const personal = {
    'send-message': [
      'text',
      'result',
      'chat',
      'from',
      'username',
      'first_name',
      'last_name',
      'title',
    ],
    'get-chat': ['result', 'username', 'first_name', 'last_name', 'title', 'description', 'bio'],
  }
  for (const [name, tool] of Object.entries(connector.tools)) {
    for (const field of personal[name])
      assert.equal(tool.fields[field], 'personal', `${name} ${field}`)
  }
})

void test('AC-20: the webhook checks the shared secret header and types an update by its edited_message', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'secret-header',
    secret: 'TELEGRAM_WEBHOOK_SECRET',
    signatureHeader: 'X-Telegram-Bot-Api-Secret-Token',
    deliveryId: { field: 'update_id' },
    registration: {
      checked: '2026-11-17',
      source: 'https://core.telegram.org/bots/api',
      manual:
        "Call setWebhook for the bot with this url, secret_token set to the connection's signing secret, and allowed_updates for the events below.",
    },
  })
  assert.deepEqual(events.type, {
    field: 'edited_message',
    present: 'message.edited',
    absent: 'message.received',
  })
  assert.deepEqual(events.id, { field: 'update_id' })
  assert.deepEqual(Object.keys(events.emits), ['message.received', 'message.edited'])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'Bot API 10.4',
    'https://core.telegram.org/bots/api',
    'https://core.telegram.org/bots/faq',
    'X-Telegram-Bot-Api-Secret-Token',
    'retry_after',
    'getUpdates',
    'allowed_updates',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  support.assertInstallsNothing(folder)
})
