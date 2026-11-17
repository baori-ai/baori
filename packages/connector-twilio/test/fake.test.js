import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

const INBOUND = 'SM1342fe1b2c904d1ab04f0fc7a58abca9'
const SENT = 'SMded05904ccb347238880ca9264e8fe1c'

void test('AC-40: the fake reads a message and lists messages in the 2010-04-01 shape', () => {
  assert.equal(fake['get-message']({ Sid: INBOUND }).direction, 'inbound')
  assert.equal(fake['get-message']().sid, INBOUND)
  const sids = (input) => fake['list-messages'](input).messages.map(({ sid }) => sid)
  assert.deepEqual(sids(), [INBOUND, SENT])
  assert.deepEqual(sids({ To: '+14017122661' }), [SENT])
  assert.deepEqual(sids({ From: '+14017122661' }), [INBOUND])
  assert.deepEqual(sids({ DateSent: '2026-11-16' }), [SENT])
  assert.deepEqual(sids({ PageSize: 1 }), [INBOUND])
  assert.equal(fake['list-messages']({ To: '+19999999999' }).end, 0)
  assert.equal(fake['list-messages']().next_page_uri, null)
})

void test('AC-40: an unknown message is refused with a 404 as Twilio does', () => {
  assert.throws(() => fake['get-message']({ Sid: 'SMmissing' }), /404 Not Found: 20404/u)
})

void test('AC-30: a sent SMS is queued with its numbers and text, and refused with none', () => {
  const sent = fake['send-sms']({ To: '+14017122661', From: '+15558675310', Body: 'On its way.' })
  assert.deepEqual(
    [sent.status, sent.to, sent.from, sent.body, sent.date_sent],
    ['queued', '+14017122661', '+15558675310', 'On its way.', null],
  )
  assert.throws(() => fake['send-sms']({ To: '+14017122661', Body: 'x' }), /21604/u)
  assert.throws(() => fake['send-sms']({ To: '+1', From: '+2', Body: '' }), /21602/u)
  assert.throws(() => fake['send-sms'](), /21604/u)
})

void test('AC-20: the sample events name the messages the fake reads, and carry their id token', () => {
  assert.equal(fake['get-message']({ Sid: events['message.received'].MessageSid }).sid, INBOUND)
  assert.equal(fake['get-message']({ Sid: events['message.status'].MessageSid }).sid, SENT)
  assert.equal(Object.hasOwn(events['message.received'], 'MessageStatus'), false)
  assert.equal(events['message.status'].MessageStatus, 'delivered')
  assert.match(headers['I-Twilio-Idempotency-Token'], /^[0-9a-f-]{36}$/u)
})
