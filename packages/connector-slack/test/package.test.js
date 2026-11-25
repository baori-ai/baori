import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'
import {
  assertInstallsNothing,
  assertSuitePasses,
  connectorPackage,
  inputAndAnswerOf,
  nestedFieldsOf,
} from '../../../test/connectors/package-support.js'

const { folder, spec, operationOf } = connectorPackage(import.meta.dirname)

const namedBy = (operation) => inputAndAnswerOf(operation, nestedFieldsOf)

void test('AC-42: the connector suite passes on @baori/connector-slack', async () => {
  await assertSuitePasses(folder, connector)
})

void test('AC-24: the package declares how Slack signs the events it sends, by name only', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'slack',
    secret: 'SLACK_SIGNING_SECRET',
    deliveryId: { field: 'event_id' },
    registration: {
      checked: '2026-11-17',
      source: 'https://api.slack.com/apis/events-api',
      manual: 'In the Slack app settings, turn on Event Subscriptions and set this Request URL.',
    },
  })
  assert.ok(connector.env.includes('SLACK_SIGNING_SECRET'))
})

void test('AC-48: the tools are two writes and two reads, each with its scopes, on slack.com', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['lookup-channel', 'read', 'channels:read'],
    ['lookup-user', 'read', 'users:read users:read.email'],
    ['post-message', 'write', 'chat:write'],
    ['reply-to-message', 'write', 'chat:write'],
  ])
  const needed = Object.values(connector.tools).flatMap((tool) => tool.scopes)
  assert.deepEqual(connector.scopes, [...new Set(needed)].sort())
  assert.deepEqual(connector.hosts, ['slack.com'])
  assert.deepEqual(spec.servers, [{ url: 'https://slack.com' }])
  assert.deepEqual(connector.env, ['SLACK_BOT_TOKEN', 'SLACK_SIGNING_SECRET'])
})

void test('AC-48: every tool reads ok false with its error word as a failure, and the fake can say it', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    assert.deepEqual(tool.failed, { field: 'ok', equals: false, reason: 'error' }, name)
  }
  const text = 'Hello'
  assert.deepEqual(fake['post-message']({ channel: 'C0UNKNOWN', text }), {
    ok: false,
    error: 'channel_not_found',
  })
  assert.deepEqual(fake['post-message']({ channel: 'C0FAKE0001' }), { ok: false, error: 'no_text' })
  assert.deepEqual(fake['reply-to-message']({ channel: 'C0FAKE0001', text }), {
    ok: false,
    error: 'thread_not_found',
  })
  assert.deepEqual(fake['lookup-user']({ email: 'nobody@example.com' }), {
    ok: false,
    error: 'users_not_found',
  })
  assert.deepEqual(fake['lookup-channel']({ channel: 'C0UNKNOWN' }), {
    ok: false,
    error: 'channel_not_found',
  })
  for (const name of ['post-message', 'reply-to-message', 'lookup-user', 'lookup-channel']) {
    assert.equal(fake[name]().ok, false, name)
    assert.equal(fake[name]({}).ok, false, name)
  }
})

void test('AC-48: a reply declares thread_ts as required, and a plain message does not', () => {
  assert.deepEqual(connector.tools['reply-to-message'].required, ['thread_ts'])
  assert.equal(connector.tools['post-message'].required, undefined)
  const body = operationOf('chatPostMessage').requestBody.content['application/json'].schema
  assert.ok(Object.hasOwn(body.properties, 'thread_ts'))
  assert.equal(body.required.includes('thread_ts'), false)
})

void test('each write says that Slack accepts no idempotency key', () => {
  for (const name of ['post-message', 'reply-to-message']) {
    assert.deepEqual(connector.tools[name].idempotency, { accepted: false })
  }
})

void test('every field of every tool has a data class, and no class names a field that is not there', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields), named, name)
  }
})

void test('the fake sends a message, a reply in its thread, and finds a person and a channel', () => {
  const channel = 'C0FAKE0001'
  const sent = fake['post-message']({ channel, text: 'Hello' })
  assert.deepEqual(sent, { ok: true, channel, ts: '1767225600.000100' })
  const reply = fake['reply-to-message']({ channel, text: 'Hello again', thread_ts: sent.ts })
  assert.deepEqual(reply, { ok: true, channel, ts: '1767225660.000200' })
  const found = fake['lookup-user']({ email: 'person@example.com' })
  assert.deepEqual([found.ok, found.user.id], [true, 'U0FAKE0001'])
  const place = fake['lookup-channel']({ channel })
  assert.deepEqual([place.ok, place.channel.id, place.channel.name], [true, channel, 'general'])
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})

void test('AC-35: the package declares its Slack approval channel with the chat:write scope', () => {
  assert.deepEqual(connector.approvals, { channel: 'slack', scopes: ['chat:write'] })
  assert.ok(connector.scopes.includes('chat:write'))
})
