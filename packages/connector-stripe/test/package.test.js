import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const spec = JSON.parse(readFileSync(join(folder, 'openapi.json'), 'utf8'))

const operationOf = (id) =>
  Object.values(spec.paths)
    .flatMap((item) => Object.values(item))
    .find((operation) => operation.operationId === id)

const fieldsOf = (schema) => Object.keys(schema?.properties ?? {})

const namedBy = (operation) => [
  ...(operation.parameters ?? []).map(({ name }) => name),
  ...Object.values(operation.requestBody?.content ?? {}).flatMap(({ schema }) => fieldsOf(schema)),
  ...fieldsOf(operation.responses[200].content['application/json'].schema),
]

void test('AC-42: the connector suite passes on @baori/connector-stripe', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
})

void test('AC-24: the package declares how Stripe signs the events it sends, by name only', () => {
  assert.deepEqual(connector.webhook, {
    signing: 'stripe',
    secret: 'STRIPE_WEBHOOK_SECRET',
    deliveryId: { field: 'id' },
    events: connector.webhook.events,
  })
  assert.ok(connector.env.includes('STRIPE_WEBHOOK_SECRET'))
})

void test('AC-47: the tools are three reads and one write with its idempotency header', () => {
  const access = Object.entries(connector.tools).map(([name, tool]) => [name, tool.access])
  assert.deepEqual(access, [
    ['create-refund', 'write'],
    ['retrieve-charge', 'read'],
    ['retrieve-customer', 'read'],
    ['retrieve-payment-intent', 'read'],
  ])
  assert.deepEqual(connector.tools['create-refund'].idempotency, {
    accepted: true,
    header: 'Idempotency-Key',
  })
})

void test('AC-47: one host, one named Stripe API version, its two env key names and form bodies', () => {
  assert.deepEqual(connector.hosts, ['api.stripe.com'])
  assert.deepEqual(spec.servers, [{ url: 'https://api.stripe.com' }])
  assert.equal(connector.version, '2024-06-20')
  assert.equal(spec.info.version, connector.version)
  assert.equal(connector.encoding, 'form')
  assert.deepEqual(connector.env, ['STRIPE_API_KEY', 'STRIPE_WEBHOOK_SECRET'])
  const body = operationOf('PostRefunds').requestBody.content
  assert.deepEqual(Object.keys(body), ['application/x-www-form-urlencoded'])
})

void test('every field of every tool has a data class, and no class names a field that is not there', () => {
  for (const [name, tool] of Object.entries(connector.tools)) {
    const named = [...new Set(namedBy(operationOf(tool.operation)))].sort()
    assert.deepEqual(Object.keys(tool.fields), named, name)
  }
})

void test('the fake answers with the ids it is asked for, and with its own when given none', () => {
  assert.equal(fake['retrieve-customer']({ customer: 'cus_9' }).id, 'cus_9')
  assert.equal(fake['retrieve-customer']().id, 'cus_fake1')
  assert.equal(fake['retrieve-charge']({ charge: 'ch_9' }).id, 'ch_9')
  assert.equal(fake['retrieve-payment-intent']({ intent: 'pi_9' }).id, 'pi_9')
  const part = fake['create-refund']({ charge: 'ch_9', amount: 500, reason: 'duplicate' })
  assert.deepEqual(
    [part.charge, part.amount, part.reason, part.status],
    ['ch_9', 500, 'duplicate', 'succeeded'],
  )
  const whole = fake['create-refund']({ payment_intent: 'pi_9', amount: -1 })
  assert.deepEqual([whole.payment_intent, whole.amount], ['pi_9', 4200])
})

void test('the package runs nothing on install and is private', () => {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  const scripts = Object.keys(manifest.scripts)
  assert.deepEqual(scripts, ['test'])
  assert.equal(manifest.private, true)
  assert.equal(manifest.type, 'module')
})
