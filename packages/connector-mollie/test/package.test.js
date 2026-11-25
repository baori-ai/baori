import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  assertFieldsClassed,
  assertInstallsNothing,
  connectorPackage,
  fieldsOf,
  inputOf,
} from '../../../test/connectors/package-support.js'
import { connector } from '../index.js'

const { folder, operationOf, readme, spec } = connectorPackage(import.meta.dirname)

const namedIn = (operation) => [
  ...inputOf(operation),
  ...Object.values(operation.responses).flatMap(({ content }) =>
    fieldsOf(content['application/json'].schema),
  ),
]

void test('AC-41: the one host, the API v2 server, the four token scopes and the key as a Bearer token', () => {
  assert.deepEqual(connector.hosts, ['api.mollie.com'])
  assert.equal(spec.servers[0].url, 'https://api.mollie.com/v2')
  assert.deepEqual(connector.scopes, [
    'payments.read',
    'refunds.read',
    'refunds.write',
    'customers.read',
  ])
  assert.deepEqual(connector.signIn, { kind: 'key' })
  assert.deepEqual(connector.env, ['MOLLIE_API_KEY'])
  assert.equal(connector.version, 'v2')
  assert.equal(connector.encoding, 'json')
})

void test('AC-47: four reads and one refund write, each with its narrowest scope and the refund with its idempotency header', () => {
  const access = Object.entries(connector.tools).map(([name, tool]) => [
    name,
    tool.access,
    tool.scopes,
  ])
  assert.deepEqual(access, [
    ['get-payment', 'read', ['payments.read']],
    ['list-payments', 'read', ['payments.read']],
    ['list-refunds', 'read', ['refunds.read']],
    ['create-refund', 'write', ['refunds.write']],
    ['get-customer', 'read', ['customers.read']],
  ])
  assert.deepEqual(connector.tools['create-refund'].idempotency, {
    accepted: true,
    header: 'Idempotency-Key',
  })
  for (const [name, tool] of Object.entries(connector.tools)) {
    if (tool.access === 'read') assert.equal(Object.hasOwn(tool, 'idempotency'), false, name)
  }
})

void test('AC-41: every field has a data class, and names, emails, payer details and descriptions are personal', () => {
  assertFieldsClassed(connector, operationOf, namedIn)
  const payment = connector.tools['get-payment'].fields
  for (const field of ['description', 'details', 'countryCode', 'locale']) {
    assert.equal(payment[field], 'personal', field)
  }
  const customer = connector.tools['get-customer'].fields
  for (const field of ['name', 'email', 'locale']) assert.equal(customer[field], 'personal', field)
  assert.equal(payment.id, 'internal')
  assert.equal(payment.amount, 'internal')
})

void test('AC-20: the webhook is an unsigned hint that fetches with get-payment by id and names no secret', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'hint',
    fetch: 'get-payment',
    state: ['status', 'amountRefunded.value', 'amountChargedBack.value'],
    deliveryId: { field: 'id' },
    registration: {
      checked: '2026-11-17',
      source: 'https://docs.mollie.com/reference/webhooks',
      manual:
        'Mollie takes the webhook address on each request: pass this URL as webhookUrl when a payment is created.',
    },
  })
  const fetch = connector.tools[connector.webhook.fetch]
  assert.equal(fetch.access, 'read')
  const input = operationOf(fetch.operation).parameters.map(({ name }) => name)
  assert.ok(input.includes(connector.webhook.deliveryId.field))
})

void test('AC-43: the README records the facts with their sources and date, the path and what is unconfirmed', () => {
  for (const words of [
    '17 November 2026',
    'HTTP executor',
    'https://mcp.mollie.com/mcp',
    'https://docs.mollie.com/docs/mollie-mcp-server',
    'https://docs.mollie.com/reference/api-idempotency',
    'https://docs.mollie.com/reference/webhooks',
    'https://docs.mollie.com/reference/webhooks-new',
    'https://docs.mollie.com/reference/rate-limiting',
    'https://docs.mollie.com/reference/authentication',
    'Idempotent-Replayed',
    'X-Mollie-Signature',
    'Retry-After',
    'Unconfirmed',
    'untrusted',
  ]) {
    assert.ok(readme.includes(words), words)
  }
})

void test('the package runs nothing on install and is published with provenance', () => {
  assertInstallsNothing(folder)
})
