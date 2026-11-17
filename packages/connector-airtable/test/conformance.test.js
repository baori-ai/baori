import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import * as support from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const airtable = support.connectorPackage(import.meta.dirname)
const { spec, operationOf, folder } = airtable
connectorSuite(folder)

const BASE = 'appFixture0000001'
const TABLE = 'tblFixture0000001'
const at = { baseId: BASE, tableIdOrName: TABLE }
const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)
const bodyOf = (tool) => operationOf(tool).requestBody?.content['application/json'].schema
const parameterOf = (tool, name) => operationOf(tool).parameters.find((one) => one.name === name)
const matches = (schema, value) => new RegExp(schema.pattern, 'u').test(value)

void test('AC-18: the connector suite passes on @baori/connector-airtable and fails on a broken package', async () => {
  await support.assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await support.assertFakeOffline(folder, connector, {
    ...fake,
    'list-records': () => fake['list-records'](at),
    'get-record': () => fake['get-record']({ ...at, recordId: 'recFixture0000002' }),
    'create-records': () => fake['create-records']({ ...at, records: [{ fields: { Name: 'x' } }] }),
    'update-records': () =>
      fake['update-records']({
        ...at,
        records: [{ id: 'recFixture0000003', fields: { Status: 'Done' } }],
      }),
    'get-base-schema': () => fake['get-base-schema']({ baseId: BASE }),
    'list-webhook-payloads': () =>
      fake['list-webhook-payloads']({ baseId: BASE, webhookId: 'achFixture0000001' }),
  })
})

void test('AC-27: every call goes to api.airtable.com, and none deletes, upserts or manages webhooks', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.airtable.com'],
  )
  assert.deepEqual(Object.entries(spec.paths).flatMap(callsOf).sort(), [
    'GET /v0/bases/{baseId}/webhooks/{webhookId}/payloads',
    'GET /v0/meta/bases',
    'GET /v0/meta/bases/{baseId}/tables',
    'GET /v0/{baseId}/{tableIdOrName}',
    'GET /v0/{baseId}/{tableIdOrName}/{recordId}',
    'PATCH /v0/{baseId}/{tableIdOrName}',
    'POST /v0/{baseId}/{tableIdOrName}',
  ])
  for (const item of Object.values(spec.paths)) {
    assert.equal(Object.hasOwn(item, 'delete'), false)
    assert.equal(Object.hasOwn(item, 'put'), false)
  }
  assert.equal(Object.hasOwn(bodyOf('update-records').properties, 'performUpsert'), false)
})

void test('AC-41: a base, table, record, view or webhook id can never name another path or resource', () => {
  const base = parameterOf('list-records', 'baseId').schema
  const table = parameterOf('list-records', 'tableIdOrName').schema
  const record = parameterOf('get-record', 'recordId').schema
  const webhook = parameterOf('list-webhook-payloads', 'webhookId').schema
  assert.equal(matches(base, BASE), true)
  for (const bad of ['', 'meta', 'appShort', `${BASE}/x`, 'tblFixture0000001', `${BASE}?x=1`])
    assert.equal(matches(base, bad), false, bad)
  for (const good of [TABLE, 'Tasks', 'Sales pipeline (2026)', "Robin's leads"])
    assert.equal(matches(table, good), true, good)
  for (const bad of ['', '..', '.', 'a/b', 'a?b', 'a#b', '%2e%2e', ' Tasks', 'x'.repeat(101)])
    assert.equal(matches(table, bad), false, bad)
  assert.equal(matches(record, 'recFixture0000001'), true)
  assert.equal(matches(record, 'recFixture0000001/x'), false)
  assert.equal(matches(webhook, 'achFixture0000001'), true)
  assert.equal(matches(webhook, BASE), false)
  for (const tool of ['get-record', 'create-records', 'update-records', 'get-base-schema'])
    assert.deepEqual(parameterOf(tool, 'baseId').schema, base, tool)
  assert.equal(parameterOf('list-records', 'pageSize').schema.maximum, 100)
  assert.equal(parameterOf('list-webhook-payloads', 'limit').schema.maximum, 50)
})

void test('AC-31: the formula only filters: a query value of list-records, never part of any path', () => {
  const formula = parameterOf('list-records', 'filterByFormula')
  assert.equal(formula.in, 'query')
  assert.equal(formula.schema.maxLength, 4000)
  for (const path of Object.keys(spec.paths)) assert.equal(path.includes('ormula'), false, path)
  for (const operation of airtable.operations.filter(
    ({ operationId }) => operationId !== 'list-records',
  ))
    assert.equal(
      (operation.parameters ?? []).some(({ name }) => name === 'filterByFormula'),
      false,
      operation.operationId,
    )
})

void test("AC-30: each tool takes only its own fields, so no tool can do another tool's work", () => {
  const own = {
    'list-records': [
      'path:baseId',
      'path:tableIdOrName',
      ...['filterByFormula', 'view', 'pageSize', 'maxRecords', 'offset'].map((n) => `query:${n}`),
    ],
    'get-record': ['path:baseId', 'path:tableIdOrName', 'path:recordId'],
    'create-records': ['path:baseId', 'path:tableIdOrName'],
    'update-records': ['path:baseId', 'path:tableIdOrName'],
    'list-bases': ['query:offset'],
    'get-base-schema': ['path:baseId'],
    'list-webhook-payloads': ['path:baseId', 'path:webhookId', 'query:cursor', 'query:limit'],
  }
  for (const [tool, wanted] of Object.entries(own)) {
    const named = (operationOf(tool).parameters ?? []).map(
      ({ name, in: where }) => `${where}:${name}`,
    )
    assert.deepEqual(named, wanted, tool)
  }
  for (const tool of [
    'list-records',
    'get-record',
    'list-bases',
    'get-base-schema',
    'list-webhook-payloads',
  ])
    assert.equal(bodyOf(tool), undefined, tool)
})

void test('AC-30: the create and update bodies take at most 10 records, and only an update names a record id', () => {
  const create = bodyOf('create-records')
  const update = bodyOf('update-records')
  for (const body of [create, update]) {
    assert.equal(body.additionalProperties, false)
    assert.deepEqual(Object.keys(body.properties), ['records', 'typecast'])
    assert.deepEqual(body.required, ['records'])
    assert.equal(body.properties.records.maxItems, 10)
    assert.equal(body.properties.records.minItems, 1)
    assert.equal(body.properties.records.items.additionalProperties, false)
  }
  assert.deepEqual(Object.keys(create.properties.records.items.properties), ['fields'])
  assert.deepEqual(Object.keys(update.properties.records.items.properties), ['id', 'fields'])
  assert.deepEqual(update.properties.records.items.required, ['id', 'fields'])
})
