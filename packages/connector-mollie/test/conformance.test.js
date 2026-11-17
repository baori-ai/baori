import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import {
  assertFakeOffline,
  assertSuiteHolds,
  connectorPackage,
} from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const { folder, operationOf, spec } = connectorPackage(import.meta.dirname)

connectorSuite(folder)

const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)

const parameter = (id, name) => operationOf(id).parameters.find((one) => one.name === name)

void test('AC-18: the connector suite passes on @baori/connector-mollie and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await assertFakeOffline(folder, connector, {
    ...fake,
    'create-refund': () =>
      fake['create-refund']({
        paymentId: 'tr_7UhSN1zuXS',
        amount: { currency: 'EUR', value: '5.00' },
      }),
  })
})

void test('AC-27: every call goes to API v2 on api.mollie.com', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.mollie.com/v2'],
  )
  const calls = Object.entries(spec.paths).flatMap(callsOf)
  assert.deepEqual(calls.sort(), [
    'GET /customers/{id}',
    'GET /payments',
    'GET /payments/{id}',
    'GET /payments/{paymentId}/refunds',
    'POST /payments/{paymentId}/refunds',
  ])
})

void test('AC-41: every id is a prefixed plain word, so no path can be widened', () => {
  const ids = [
    ['get-payment', 'id', 'tr_'],
    ['list-refunds', 'paymentId', 'tr_'],
    ['create-refund', 'paymentId', 'tr_'],
    ['get-customer', 'id', 'cst_'],
    ['list-payments', 'from', 'tr_'],
    ['list-payments', 'profileId', 'pfl_'],
  ]
  for (const [id, name, prefix] of ids) {
    const plain = new RegExp(parameter(id, name).schema.pattern, 'u')
    for (const bad of ['../customers', `${prefix}a/b`, `${prefix}a?b=1`, prefix, 'x_abc']) {
      assert.equal(plain.test(bad), false, `${id} ${name} ${bad}`)
    }
    assert.equal(plain.test(`${prefix}7UhSN1zuXS`), true, id)
  }
})

void test('AC-41: a list reads at most fifty payments a page, in a stated order', () => {
  assert.equal(parameter('list-payments', 'limit').schema.maximum, 50)
  assert.deepEqual(parameter('list-payments', 'sort').schema.enum, ['asc', 'desc'])
})

void test('AC-47: a refund states its amount and currency and takes nothing that reroutes money', () => {
  const body = operationOf('create-refund').requestBody.content['application/json'].schema
  assert.equal(body.additionalProperties, false)
  assert.deepEqual(Object.keys(body.properties), ['amount', 'description', 'testmode'])
  assert.deepEqual(body.required, ['amount'])
  assert.equal(body.properties.amount.additionalProperties, false)
  assert.deepEqual(body.properties.amount.required, ['currency', 'value'])
  const value = new RegExp(body.properties.amount.properties.value.pattern, 'u')
  for (const bad of ['10', '10.5', '-1.00', '1e3', '10.00 '])
    assert.equal(value.test(bad), false, bad)
  assert.equal(value.test('10.00'), true)
  assert.ok(Object.keys(operationOf('create-refund').responses).includes('201'))
})
