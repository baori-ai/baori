import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connector } from '../index.js'
import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  inputAndAnswerOf,
} from '../../../test/connectors/package-support.js'

const { folder, readme, operationOf } = connectorPackage(import.meta.dirname)

const READ = ['read_orders', 'read_customers', 'read_products']

void test('AC-41: no fixed host, the myshopify.com site rule, four scopes and the key in its own header', () => {
  assert.deepEqual(connector.hosts, [])
  assert.equal(connector.siteHost, '.myshopify.com')
  assert.deepEqual(connector.scopes, [
    'read_customers',
    'read_orders',
    'read_products',
    'write_orders',
  ])
  assert.deepEqual(connector.signIn, { kind: 'key', header: 'X-Shopify-Access-Token' })
  assert.equal(connector.version, '2026-10')
  assert.deepEqual(connector.env, ['SHOPIFY_ACCESS_TOKEN', 'SHOPIFY_WEBHOOK_SECRET'])
})

void test('AC-41: each tool is read or write with its one narrowest scope', () => {
  const declared = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes.join(' '),
  ])
  assert.deepEqual(declared, [
    ['get-order', 'read', 'read_orders'],
    ['search-orders', 'read', 'read_orders'],
    ['get-customer', 'read', 'read_customers'],
    ['get-product', 'read', 'read_products'],
    ['add-order-tags', 'write', 'write_orders'],
  ])
  for (const tool of Object.values(connector.tools)) {
    assert.equal(tool.access === 'read', READ.includes(tool.scopes[0]))
    assert.equal(tool.access === 'read', tool.query === true)
  }
  assert.deepEqual(connector.tools['add-order-tags'].idempotency, { accepted: false })
  assert.equal(Object.hasOwn(connector.tools, 'create-refund'), false)
})

void test('AC-41: every field of every tool has a data class, and names, email, phone and notes are personal', () => {
  assertFieldsClassed(connector, operationOf, inputAndAnswerOf)
  const { tools } = connector
  for (const field of [
    'displayName',
    'firstName',
    'lastName',
    'emailAddress',
    'phoneNumber',
    'note',
  ]) {
    assert.equal(tools['get-customer'].fields[field], 'personal', field)
  }
  assert.equal(tools['get-order'].fields.note, 'personal')
  assert.equal(tools['search-orders'].fields.search, 'personal')
  assert.equal(tools['get-product'].fields.title, 'public')
})

void test('AC-20: the webhook is base64 hmac-sha256 over the raw body in X-Shopify-Hmac-Sha256, no timestamp', () => {
  const { events, ...signing } = connector.webhook
  assert.deepEqual(signing, {
    signing: 'hmac-sha256',
    secret: 'SHOPIFY_WEBHOOK_SECRET',
    signatureHeader: 'X-Shopify-Hmac-Sha256',
    encoding: 'base64',
    algorithm: 'sha256',
    timestamp: false,
    deliveryId: { header: 'X-Shopify-Webhook-Id' },
    registration: {
      checked: '2026-11-17',
      source:
        'https://shopify.dev/docs/api/admin-graphql/latest/mutations/webhookSubscriptionCreate',
      manual:
        "Subscribe to the events below with this URL, in JSON, as Shopify's webhook pages describe.",
    },
  })
  assert.deepEqual(events.type, { header: 'X-Shopify-Topic' })
  assert.deepEqual(events.id, { header: 'X-Shopify-Webhook-Id' })
  assert.deepEqual(Object.keys(events.emits), [
    'orders/create',
    'orders/updated',
    'customers/create',
  ])
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    '2026-10',
    'https://shopify.dev/docs/api/admin-graphql',
    'https://shopify.dev/docs/apps/build/webhooks/subscribe/https',
    'https://shopify.dev/docs/apps/build/apis/graphql-admin/rate-limits',
    'THROTTLED',
    'Unconfirmed',
    'refundCreate',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})
