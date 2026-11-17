import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

void test('AC-40: the fake sends to a known chat and answers ok with the sent message', () => {
  const sent = fake['send-message']({ chat_id: '1111111', text: 'On its way.', parse_mode: 'HTML' })
  assert.equal(sent.ok, true)
  assert.equal(sent.result.text, 'On its way.')
  assert.equal(sent.result.chat.id, 1111111)
  assert.equal(sent.result.from.is_bot, true)
  const group = fake['send-message']({ chat_id: '@orderhelp', text: 'Hello.' })
  assert.equal(group.result.chat.title, 'Order help')
})

void test('AC-40: the fake refuses an unknown or malformed chat, an empty text and an unknown parse mode', () => {
  assert.throws(() => fake['send-message']({ chat_id: '42', text: 'x' }), /chat not found/u)
  assert.throws(() => fake['send-message'](), /chat_id is empty/u)
  assert.throws(() => fake['send-message']({ chat_id: '1111111', text: '' }), /text is empty/u)
  assert.throws(
    () => fake['send-message']({ chat_id: '1111111', text: 'x'.repeat(4097) }),
    /text is empty/u,
  )
  const markdown = { chat_id: '1111111', text: 'x', parse_mode: 'Markdown' }
  assert.throws(() => fake['send-message'](markdown), /unsupported parse_mode/u)
})

void test('AC-40: the fake reads a chat by its id or its username', () => {
  assert.equal(fake['get-chat']({ chat_id: '1111111' }).result.type, 'private')
  assert.equal(fake['get-chat']({ chat_id: '@orderhelp' }).result.id, -1001234567890)
  assert.throws(() => fake['get-chat'](), /chat_id is empty/u)
  assert.throws(() => fake['get-chat']({ chat_id: '@nobodyhere' }), /chat not found/u)
})

void test('AC-20: each sample update carries its update id and exactly one of message or edited_message', () => {
  assert.equal(events['message.received'].update_id, 10000)
  assert.equal(Object.hasOwn(events['message.received'], 'edited_message'), false)
  assert.equal(events['message.edited'].update_id, 10001)
  assert.equal(Object.hasOwn(events['message.edited'], 'message'), false)
  assert.equal(headers['Content-Type'], 'application/json')
})
