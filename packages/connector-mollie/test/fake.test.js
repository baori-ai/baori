import assert from 'node:assert/strict'
import { test } from 'node:test'
import { URLSearchParams } from 'node:url'

import fake, { notice } from '../fake.js'

const PAID = 'tr_7UhSN1zuXS'
const euros = (value) => ({ currency: 'EUR', value })

void test('AC-40: the fake reads a payment, a customer and the refunds of a payment in the API v2 shape', () => {
  const payment = fake['get-payment']({ id: PAID })
  assert.equal(payment.status, 'paid')
  assert.deepEqual(payment.amountRemaining, euros('39.95'))
  assert.equal(fake['get-payment']().id, PAID)
  assert.equal(fake['get-customer']({ id: payment.customerId }).email, 'robin.example@example.com')
  assert.equal(fake['get-customer']().name, 'Robin Example')
  const listed = fake['list-refunds']({ paymentId: PAID })
  assert.equal(listed.count, 1)
  assert.equal(listed._embedded.refunds[0].paymentId, PAID)
  assert.equal(fake['list-refunds']({ paymentId: 'tr_4qqhO89gsT' }).count, 0)
  assert.equal(fake['list-refunds']().count, 1)
})

void test('AC-40: an unknown id is refused with a 404 as Mollie does', () => {
  assert.throws(() => fake['get-payment']({ id: 'tr_missing' }), /404 Not Found/u)
  assert.throws(() => fake['get-customer']({ id: 'cst_missing' }), /404 Not Found/u)
  assert.throws(() => fake['list-refunds']({ paymentId: 'tr_missing' }), /404 Not Found/u)
})

void test('AC-40: a list pages from a payment id, newest first or oldest first', () => {
  const ids = (input) => fake['list-payments'](input)._embedded.payments.map(({ id }) => id)
  assert.deepEqual(ids(), [PAID, 'tr_4qqhO89gsT'])
  assert.deepEqual(ids({ sort: 'asc' }), ['tr_4qqhO89gsT', PAID])
  assert.deepEqual(ids({ from: 'tr_4qqhO89gsT' }), ['tr_4qqhO89gsT'])
  assert.deepEqual(ids({ limit: 1 }), [PAID])
  assert.deepEqual(ids({ from: 'tr_missing' }), [])
  assert.equal(fake['list-payments']({ limit: 1 }).count, 1)
})

void test('AC-47: a refund is queued for a stated amount up to what remains, and refused past it', () => {
  const made = fake['create-refund']({
    paymentId: PAID,
    amount: euros('39.95'),
    description: 'Late delivery',
  })
  assert.deepEqual(
    [made.status, made.paymentId, made.amount.value, made.description],
    ['queued', PAID, '39.95', 'Late delivery'],
  )
  assert.equal(fake['create-refund']({ paymentId: PAID, amount: euros('1.00') }).description, '')
  const refused = /422 Unprocessable Entity/u
  assert.throws(() => fake['create-refund']({ paymentId: PAID, amount: euros('39.96') }), refused)
  assert.throws(() => fake['create-refund']({ paymentId: PAID, amount: euros('0.00') }), refused)
  const dollars = { currency: 'USD', value: '1.00' }
  assert.throws(() => fake['create-refund']({ paymentId: PAID, amount: dollars }), refused)
  assert.throws(() => fake['create-refund']({ paymentId: PAID }), refused)
  assert.throws(
    () => fake['create-refund']({ paymentId: 'tr_4qqhO89gsT', amount: euros('1.00') }),
    refused,
  )
  assert.throws(() => fake['create-refund'](), refused)
})

void test('AC-20: the sample notice is a form naming only the payment id the fake reads', () => {
  const fields = new URLSearchParams(notice)
  assert.deepEqual([...fields.keys()], ['id'])
  assert.equal(fake['get-payment']({ id: fields.get('id') }).id, PAID)
})
