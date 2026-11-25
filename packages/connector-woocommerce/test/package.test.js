import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  inputOf,
  propertiesOf,
} from '../../../test/connectors/package-support.js'

const { folder, readme, operationOf } = connectorPackage(import.meta.dirname)

const named = (operation) => {
  const code = Object.keys(operation.responses).find((one) => one.startsWith('2'))
  const answer = operation.responses[code].content['application/json'].schema
  return [...inputOf(operation, propertiesOf), ...propertiesOf(answer)]
}

void test('AC-27: no fixed host, the store names its whole host, and the key and secret go as basic auth', () => {
  assert.deepEqual(connector.hosts, [])
  assert.equal(connector.siteHost, '.')
  assert.deepEqual(connector.scopes, ['read', 'write'])
  assert.deepEqual(connector.signIn, { kind: 'key', basic: true })
  assert.equal(connector.version, 'wc/v3')
  assert.deepEqual(connector.env, [
    'WOOCOMMERCE_CONSUMER_KEY',
    'WOOCOMMERCE_CONSUMER_SECRET',
    'WOOCOMMERCE_WEBHOOK_SECRET',
  ])
})

void test('AC-41: each tool is read or write with the one key permission it needs', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['get-order', 'read', 'read'],
    ['search-orders', 'read', 'read'],
    ['get-customer', 'read', 'read'],
    ['get-product', 'read', 'read'],
    ['add-order-note', 'write', 'write'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.deepEqual(tool.scopes, [tool.access])
  }
  assert.deepEqual(connector.tools['add-order-note'].idempotency, { accepted: false })
  for (const left of ['create-refund', 'update-order', 'update-order-status']) {
    assert.equal(Object.hasOwn(connector.tools, left), false, left)
  }
})

void test('AC-41: every field of every tool has a data class, and names, addresses, email and notes are personal', () => {
  assertFieldsClassed(connector, operationOf, named)
  const { tools } = connector
  for (const tool of ['get-order', 'search-orders', 'get-customer']) {
    for (const field of ['billing', 'shipping', 'first_name', 'last_name', 'email', 'phone']) {
      assert.equal(tools[tool].fields[field], 'personal', `${tool} ${field}`)
    }
  }
  assert.equal(tools['get-order'].fields.customer_note, 'personal')
  assert.equal(tools['search-orders'].fields.search, 'personal')
  assert.equal(tools['add-order-note'].fields.note, 'personal')
  assert.equal(tools['get-product'].fields.name, 'public')
})

void test('AC-20: the webhook is base64 hmac-sha256 over the raw body in X-WC-Webhook-Signature, no timestamp', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'hmac-sha256',
    secret: 'WOOCOMMERCE_WEBHOOK_SECRET',
    signatureHeader: 'X-WC-Webhook-Signature',
    encoding: 'base64',
    algorithm: 'sha256',
    timestamp: false,
    deliveryId: { field: 'id', header: 'X-WC-Webhook-Topic', with: 'date_modified_gmt' },
    registration: {
      checked: '2026-11-17',
      source: 'https://woocommerce.github.io/woocommerce-rest-api-docs/',
      manual:
        "WooCommerce holds one topic per webhook: add one webhook per event below with this delivery URL and the connection's signing secret as its secret.",
    },
  })
  assert.deepEqual(events.type, { header: 'X-WC-Webhook-Topic' })
  assert.deepEqual(events.id, {
    field: 'id',
    header: 'X-WC-Webhook-Topic',
    with: 'date_modified_gmt',
  })
  assert.equal(Object.hasOwn(events, 'occurredAt'), false)
  assert.deepEqual(Object.keys(events.emits), [
    'order.created',
    'order.updated',
    'customer.created',
  ])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'MCP Adapter',
    'https://woocommerce.github.io/woocommerce-rest-api-docs/',
    'https://developer.woocommerce.com/2026/10/21/woocommerce-11-3-mcp/',
    'X-WC-Webhook-Signature',
    'read_write',
    'Unconfirmed',
    'refund',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})
