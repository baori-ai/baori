import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

const PERSON = '16505551234'
const RECEIVED = events['message.received'].id

void test('AC-40: the fake accepts a text and a template with a wamid, as the Cloud API answers', () => {
  const text = fake['send-text']({ to: PERSON, text: { body: 'On its way.' } })
  assert.deepEqual(text.contacts, [{ input: PERSON, wa_id: PERSON }])
  assert.match(text.messages[0].id, /^wamid\./u)
  assert.equal(text.messages[0].message_status, 'accepted')
  const template = fake['send-template']({
    to: PERSON,
    phone_number_id: '106540352242922',
    template: { name: 'order_update', language: { code: 'en_US' } },
  })
  assert.equal(template.messaging_product, 'whatsapp')
})

void test('AC-40: the fake refuses a message with no text, template, number or a wrong sender', () => {
  assert.throws(() => fake['send-text']({ to: PERSON }), /error 100,/u)
  assert.throws(() => fake['send-text'](), /error 100,/u)
  assert.throws(() => fake['send-text']({ to: '+1', text: { body: 'x' } }), /error 131009,/u)
  assert.throws(
    () => fake['send-template']({ to: PERSON, template: { name: 'x' } }),
    /error 132001,/u,
  )
  assert.throws(() => fake['send-template'](), /error 132001,/u)
  const wrong = { to: PERSON, phone_number_id: '1', text: { body: 'x' } }
  assert.throws(() => fake['send-text'](wrong), /error 100,/u)
})

void test('AC-30: a received message is marked read by its wamid, and an id that is no wamid is refused', () => {
  assert.deepEqual(fake['mark-read']({ message_id: RECEIVED }), { success: true })
  assert.throws(() => fake['mark-read']({ message_id: 'ABGGFlA5FpafAgo6EhvG' }), /error 131009,/u)
  assert.throws(() => fake['mark-read'](), /error 131009,/u)
})

void test('AC-20: the sample events carry the number they came to, and a status names its message', () => {
  for (const event of Object.values(events)) {
    assert.equal(event.metadata.phone_number_id, '106540352242922')
  }
  assert.equal(Object.hasOwn(events['message.received'], 'status'), false)
  assert.equal(events['message.status'].status, 'delivered')
  assert.equal(headers['Content-Type'], 'application/json')
})
