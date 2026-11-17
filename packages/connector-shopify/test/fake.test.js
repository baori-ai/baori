import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

const ORDER = 'gid://shopify/Order/5101'

void test('AC-40: the fake reads an order, a customer and a product in the GraphQL data shape with its cost', () => {
  const order = fake['get-order']({ variables: { id: ORDER } })
  assert.equal(order.data.order.name, '#1001')
  assert.equal(order.data.order.lineItems.nodes[0].sku, 'MUG-1')
  assert.equal(order.extensions.cost.throttleStatus.restoreRate, 100)
  const customer = fake['get-customer']({ variables: { id: 'gid://shopify/Customer/7201' } })
  assert.equal(customer.data.customer.defaultEmailAddress.emailAddress, 'robin.example@example.com')
  const product = fake['get-product']({ variables: { id: 'gid://shopify/Product/9301' } })
  assert.equal(product.data.product.variants.nodes[0].price, '21.25')
})

void test('AC-40: an unknown id answers null data as Shopify does, and an empty input reads nothing', () => {
  assert.equal(fake['get-order']({ variables: { id: 'gid://shopify/Order/1' } }).data.order, null)
  assert.equal(fake['get-customer']().data.customer, null)
  assert.equal(fake['get-product']({}).data.product, null)
})

void test('AC-40: a search matches the name, note and tags, newest first, with no line items', () => {
  const all = fake['search-orders']({ variables: { first: 10 } }).data.orders
  assert.deepEqual(
    all.nodes.map(({ name }) => name),
    ['#1001', '#1002'],
  )
  assert.equal(Object.hasOwn(all.nodes[0], 'lineItems'), false)
  const one = fake['search-orders']({ variables: { search: 'GIFT', first: 1 } }).data.orders
  assert.deepEqual(one.pageInfo, { hasNextPage: false, endCursor: null })
  assert.equal(
    fake['search-orders']({ variables: { first: 1 } }).data.orders.pageInfo.hasNextPage,
    true,
  )
})

void test('AC-40: add-order-tags answers the order node, or a user error for an unknown order', () => {
  const added = fake['add-order-tags']({ variables: { id: ORDER, tags: ['vip'] } })
  assert.deepEqual(added.data.tagsAdd, { node: { id: ORDER }, userErrors: [] })
  const missing = fake['add-order-tags']({
    variables: { id: 'gid://shopify/Order/1', tags: ['x'] },
  })
  assert.equal(missing.data.tagsAdd.node, null)
  assert.equal(missing.data.tagsAdd.userErrors[0].message, 'Order not found')
})

void test('AC-55: the sample events carry the global id the tools read, and the headers name the topic', () => {
  const read = fake['get-order']({
    variables: { id: events['orders/create'].admin_graphql_api_id },
  })
  assert.equal(read.data.order.id, ORDER)
  assert.equal(events['orders/updated'].fulfillment_status, 'fulfilled')
  assert.equal(events['customers/create'].admin_graphql_api_id, 'gid://shopify/Customer/7201')
  assert.equal(headers['X-Shopify-Topic'], 'orders/create')
})
