import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkConnector } from '../src/index.js'

const example = JSON.parse(
  readFileSync(new URL('../examples/connectors/connector-mail.json', import.meta.url), 'utf8'),
) as { tools: Record<string, Record<string, unknown>> }

void test('FR-9: a mail tool may declare a composed message with its sender, and a raw message kind is refused', () => {
  assert.equal(checkConnector(example).ok, true)
  const tool = example.tools['send-message'] ?? {}
  const raw = { ...tool, message: { kind: 'raw', field: 'raw' } }
  assert.equal(checkConnector({ ...example, tools: { 'send-message': raw } }).ok, false)
})

void test('AC-4: a write declares each addressee role and one sender, and an unknown role or two senders are refused', () => {
  const tool = example.tools['send-message'] ?? {}
  const withTool = (changed: Record<string, unknown>): unknown => ({
    ...example,
    tools: { 'send-message': { ...tool, ...changed } },
  })
  assert.deepEqual(Object.values(tool.addresses ?? {}), ['to', 'cc', 'bcc', 'replyTo', 'invitees'])
  assert.equal(checkConnector(withTool({ sender: { connection: 'mail.from' } })).ok, true)
  assert.equal(checkConnector(withTool({ addresses: {} })).ok, true)
  assert.equal(checkConnector(withTool({ addresses: { to: 'someone' } })).ok, false)
  assert.equal(checkConnector(withTool({ addresses: { 'to.': 'to' } })).ok, false)
  assert.equal(checkConnector(withTool({ sender: { field: 'from', signedIn: true } })).ok, false)
})

void test('AC-132: a message may name the switch that sends it to a person, by one field and one value', () => {
  const tool = example.tools['send-message'] ?? {}
  const withWhen = (when: unknown): boolean =>
    checkConnector({
      ...example,
      tools: { 'send-message': { ...tool, says: { field: 'body', when } } },
    }).ok
  assert.equal(withWhen({ field: 'visibility', equals: 'public' }), true)
  assert.equal(withWhen({ field: 'comment.public', equals: true }), true)
  assert.equal(withWhen({ field: 'comment.public' }), false)
  assert.equal(withWhen({ field: 'comment.', equals: true }), false)
  assert.equal(withWhen({ field: 'public', equals: 1 }), false)
  const maySay = (field: unknown): boolean =>
    checkConnector({ ...example, tools: { 'send-message': { ...tool, maySay: field } } }).ok
  assert.equal(maySay('message.reason'), true)
  assert.equal(maySay('message.'), false)
})
