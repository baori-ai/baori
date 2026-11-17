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

const bodyOf = (id) => operationOf(id).requestBody.content['application/json'].schema

connectorSuite(folder)

void test('AC-18: the connector suite passes on @baori/connector-shopify and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await assertFakeOffline(folder, connector, fake)
})

void test('AC-41: each tool sends one fixed GraphQL document, so no tool reaches past its scope', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const body = bodyOf(tool.operation)
    assert.equal(body.additionalProperties, false, name)
    assert.deepEqual(body.required, ['variables'], name)
    assert.equal(typeof body.properties.query.const, 'string', name)
    assert.equal(body.properties.variables.additionalProperties, false, name)
  }
  const roots = Object.fromEntries(
    Object.entries(connector.tools).map(([name, tool]) => [
      name,
      /\{ (\w+)\(/u.exec(bodyOf(tool.operation).properties.query.const)?.[1],
    ]),
  )
  assert.deepEqual(roots, {
    'add-order-tags': 'tagsAdd',
    'get-customer': 'customer',
    'get-order': 'order',
    'get-product': 'product',
    'search-orders': 'orders',
  })
})

void test('AC-41: every id is a global id of its own kind, so add-order-tags tags an order and nothing else', () => {
  for (const [id, kind] of [
    ['getOrder', 'Order'],
    ['getCustomer', 'Customer'],
    ['getProduct', 'Product'],
    ['addOrderTags', 'Order'],
  ]) {
    const plain = new RegExp(bodyOf(id).properties.variables.properties.id.pattern, 'u')
    assert.equal(plain.test(`gid://shopify/${kind}/5101`), true, id)
    for (const bad of ['gid://shopify/Customer/1', 'gid://shopify/Product/1', '5101', '']) {
      if (!bad.includes(`/${kind}/`)) assert.equal(plain.test(bad), false, `${id} ${bad}`)
    }
  }
  const tags = bodyOf('addOrderTags').properties.variables.properties.tags
  assert.equal(tags.maxItems, 10)
  assert.equal(new RegExp(tags.items.pattern, 'u').test('a, b'), false)
})

void test('AC-41: a search reads at most fifty orders a page with a bounded search text', () => {
  const variables = bodyOf('searchOrders').properties.variables
  assert.equal(variables.properties.first.maximum, 50)
  assert.equal(variables.properties.search.maxLength, 200)
  assert.equal(connector.tools['search-orders'].query, true)
})

void test('AC-41: every call goes to the pinned 2026-10 version on the store host, one address per tool', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://{site}/admin/api/2026-10'],
  )
  for (const path of Object.keys(spec.paths)) assert.match(path, /^\/graphql\.json#[a-z-]+$/u)
})
