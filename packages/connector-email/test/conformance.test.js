import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import fake from '../fake.js'
import { connector } from '../index.js'
import { assertSuiteHolds, connectorPackage } from '../../../test/connectors/package-support.js'

const { folder } = connectorPackage(import.meta.dirname)

connectorSuite(folder)

void test('AC-27: the connector suite passes on @baori/connector-email and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-27: the fake searches and reads its seeded inbox by plain fields', () => {
  assert.deepEqual(
    fake['search-mail']({}).messages.map(({ id }) => id),
    ['2', '1'],
  )
  assert.deepEqual(
    fake['search-mail']({
      from: 'ada',
      since: '2026-11-01',
      before: '2026-11-03',
      limit: 5,
    }).messages.map(({ id }) => id),
    ['1'],
  )
  assert.deepEqual(fake['search-mail']({ subject: 'nothing like this' }).messages, [])
  const one = fake['read-mail']({ id: '1' })
  assert.equal(one.subject, 'A question about your work')
  assert.equal(one.truncated, false)
  assert.throws(() => fake['read-mail']({ id: '9' }), /no message has the id 9/u)
})

void test('AC-27: the fake sends from the fixed address into its outbox and refuses no recipient', () => {
  const sent = fake['send-mail']({ to: ['ada.example@example.com'], subject: 'Hi', body: 'Hello' })
  assert.equal(sent.from, 'sales@example.com')
  assert.deepEqual(sent.to, ['ada.example@example.com'])
  assert.match(sent.id, /^<fake-\d+@example\.com>$/u)
  assert.equal(
    fake['send-mail']({ from: 'desk@example.com', to: ['b@example.com'], subject: 'S', body: 'B' })
      .from,
    'desk@example.com',
  )
  assert.throws(() => fake['send-mail']({ subject: 'S', body: 'B' }), /no valid recipients/u)
})
