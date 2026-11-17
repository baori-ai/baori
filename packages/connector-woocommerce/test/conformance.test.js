import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'
import {
  assertFakeOffline,
  assertSuiteHolds,
  connectorPackage,
} from '../../../test/connectors/package-support.js'

const { folder, spec, operationOf } = connectorPackage(import.meta.dirname)

const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)

const parameter = (id, name) => operationOf(id).parameters.find((one) => one.name === name)

connectorSuite(folder)

void test('AC-18: the connector suite passes on @baori/connector-woocommerce and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await assertFakeOffline(folder, connector, fake)
})

void test('AC-27: every call goes to wc/v3 on the store host the connection names', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://{site}/wp-json/wc/v3'],
  )
  const calls = Object.entries(spec.paths).flatMap(callsOf)
  assert.deepEqual(calls.sort(), [
    'GET /customers/{id}',
    'GET /orders',
    'GET /orders/{id}',
    'GET /products/{id}',
    'POST /orders/{id}/notes',
  ])
})

void test('AC-41: every id is a whole number, so no path can be widened', () => {
  for (const id of ['getOrder', 'getCustomer', 'getProduct', 'addOrderNote']) {
    const { schema } = parameter(id, 'id')
    assert.equal(schema.type, 'integer', id)
    assert.equal(schema.minimum, 1, id)
  }
})

void test('AC-41: a search reads at most fifty orders a page with a bounded search text and no trashed orders', () => {
  assert.equal(parameter('searchOrders', 'per_page').schema.maximum, 50)
  assert.equal(parameter('searchOrders', 'search').schema.maxLength, 200)
  assert.equal(parameter('searchOrders', 'status').schema.enum.includes('trash'), false)
})

void test('AC-41: an order note takes only its text, so it never notifies the customer', () => {
  const body = operationOf('addOrderNote').requestBody.content['application/json'].schema
  assert.equal(body.additionalProperties, false)
  assert.deepEqual(Object.keys(body.properties), ['note'])
  assert.deepEqual(body.required, ['note'])
  assert.equal(body.properties.note.maxLength, 2000)
})
