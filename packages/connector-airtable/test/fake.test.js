import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

const BASE = 'appFixture0000001'
const at = { baseId: BASE, tableIdOrName: 'Tasks' }
const ids = (page) => page.records.map(({ id }) => id)

void test('AC-40: records are listed by formula, cap and page, and a table is found by id or name', () => {
  assert.equal(fake['list-records'](at).records.length, 3)
  const todo = fake['list-records']({ ...at, filterByFormula: "{Status} = 'Todo'" })
  assert.deepEqual(ids(todo), ['recFixture0000001', 'recFixture0000003'])
  const first = fake['list-records']({ ...at, pageSize: 2 })
  assert.equal(first.records.length, 2)
  const next = fake['list-records']({ ...at, pageSize: 2, offset: first.offset })
  assert.deepEqual(ids(next), ['recFixture0000003'])
  assert.equal(next.offset, undefined)
  assert.equal(fake['list-records']({ ...at, maxRecords: 1 }).records.length, 1)
  assert.throws(() => fake['list-records']({ ...at, filterByFormula: 'DELETE()' }), /422/u)
  assert.throws(() => fake['list-records']({ ...at, tableIdOrName: 'Nope' }), /TABLE_NOT_FOUND/u)
  assert.throws(() => fake['list-records']({ ...at, baseId: 'appOther000000001' }), /404/u)
})

void test('AC-40: one record is read, and an unknown record is a 404', () => {
  assert.equal(fake['get-record']({ ...at, recordId: 'recFixture0000002' }).fields.Status, 'Done')
  assert.throws(() => fake['get-record']({ ...at, recordId: 'recNope0000000000' }), /404/u)
})

void test('AC-30: a create or update takes 1 to 10 records, and an update changes only the cells it names', () => {
  const { records } = fake['create-records']({ ...at, records: [{ fields: { Name: 'New' } }] })
  assert.match(records[0].id, /^rec[A-Za-z0-9]{14}$/u)
  assert.equal(fake['get-record']({ ...at, recordId: records[0].id }).fields.Name, 'New')
  const many = Array.from({ length: 11 }, () => ({ fields: {} }))
  assert.throws(() => fake['create-records']({ ...at, records: many }), /422/u)
  assert.throws(() => fake['create-records']({ ...at, records: [] }), /422/u)
  const changed = fake['update-records']({
    ...at,
    records: [{ id: 'recFixture0000001', fields: { Status: 'Done' } }],
  })
  assert.deepEqual(changed.records[0].fields, {
    Name: 'Review Q3 budget',
    Status: 'Done',
    Owner: 'robin.example@example.com',
  })
  assert.throws(
    () => fake['update-records']({ ...at, records: [{ id: 'recNope0000000000', fields: {} }] }),
    /404/u,
  )
})

void test('AC-40: the bases and a base schema are read', () => {
  assert.equal(fake['list-bases']().bases[0].id, BASE)
  assert.equal(fake['get-base-schema']({ baseId: BASE }).tables[0].name, 'Tasks')
  assert.throws(() => fake['get-base-schema']({ baseId: 'appOther000000001' }), /404/u)
})

void test('AC-22: the payloads a ping names are read from a cursor, and the next cursor holds nothing new', () => {
  const ask = { baseId: BASE, webhookId: events['webhook.ping'].webhook.id }
  const first = fake['list-webhook-payloads'](ask)
  assert.equal(first.payloads.length, 1)
  assert.equal(first.cursor, 2)
  assert.deepEqual(fake['list-webhook-payloads']({ ...ask, cursor: first.cursor }).payloads, [])
  assert.throws(
    () => fake['list-webhook-payloads']({ ...ask, webhookId: 'achOther000000001' }),
    /404/u,
  )
})

void test('AC-20: the ping sample names only its base, its webhook and its time', () => {
  assert.deepEqual(Object.keys(events['webhook.ping']), ['base', 'webhook', 'timestamp'])
  assert.equal(events['webhook.ping'].base.id, BASE)
  assert.equal(headers['Content-Type'], 'application/json')
})
