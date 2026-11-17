import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

void test('AC-40: the fake reads an order, a customer and a product in the REST v3 shape', () => {
  const order = fake['get-order']({ id: 727 })
  assert.equal(order.number, '727')
  assert.equal(order.line_items[0].sku, 'MUG-1')
  assert.equal(order.billing.email, 'robin.example@example.com')
  assert.equal(fake['get-customer']({ id: 25 }).username, 'robin.example')
  assert.equal(fake['get-product']({ id: '794' }).stock_status, 'instock')
})

void test('AC-40: an unknown id is refused with a 404 as the store does, and no id reads the first sample', () => {
  assert.throws(() => fake['get-order']({ id: 1 }), /404 Not Found/u)
  assert.throws(() => fake['get-customer']({ id: 1 }), /404 Not Found/u)
  assert.throws(() => fake['get-product']({ id: 1 }), /404 Not Found/u)
  assert.throws(() => fake['add-order-note']({ id: 1, note: 'x' }), /404 Not Found/u)
  assert.equal(fake['get-order']().id, 727)
  assert.equal(fake['get-customer']({}).id, 25)
  assert.equal(fake['add-order-note']().note, '')
})

void test('AC-40: a search matches text, status, customer and dates, newest first, a page at a time', () => {
  const ids = (input) => fake['search-orders'](input).map(({ id }) => id)
  assert.deepEqual(ids(), [727, 728])
  assert.deepEqual(ids({ search: 'BACK DOOR' }), [727])
  assert.deepEqual(ids({ status: 'completed' }), [728])
  assert.deepEqual(ids({ status: 'any', customer: 25 }), [727, 728])
  assert.deepEqual(ids({ customer: 26 }), [])
  assert.deepEqual(ids({ after: '2026-11-16T12:00:00' }), [727])
  assert.deepEqual(ids({ before: '2026-11-16T12:00:00' }), [728])
  assert.deepEqual(ids({ per_page: 1, page: 2 }), [728])
})

void test('AC-40: add-order-note answers the added private note', () => {
  const added = fake['add-order-note']({ id: 727, note: 'Called the customer.' })
  assert.equal(added.note, 'Called the customer.')
  assert.equal(added.customer_note, false)
  assert.equal(fake['add-order-note']({ id: 727 }).note, '')
})

void test('AC-55: the sample events carry the ids the tools read, and the headers name the topic', () => {
  assert.equal(fake['get-order']({ id: events['order.created'].id }).id, 727)
  assert.equal(events['order.updated'].status, 'completed')
  assert.equal(fake['get-customer']({ id: events['customer.created'].id }).id, 25)
  assert.equal(headers['X-WC-Webhook-Topic'], 'order.created')
  assert.equal(headers['X-WC-Webhook-Resource'], 'order')
})
