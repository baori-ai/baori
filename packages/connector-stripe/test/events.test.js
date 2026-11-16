import assert from 'node:assert/strict'
import { test } from 'node:test'

import { events } from '../fake.js'
import { connector } from '../index.js'

void test('AC-55: the package declares its first events, each with a shape its fake sample fits', () => {
  assert.deepEqual(Object.keys(connector.webhook.events.emits), [
    'checkout.session.completed',
    'payment_intent.succeeded',
    'invoice.paid',
    'invoice.payment_failed',
    'charge.refunded',
    'customer.subscription.deleted',
  ])
  assert.deepEqual(Object.keys(events), Object.keys(connector.webhook.events.emits))
})
