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

const { folder, operationOf } = connectorPackage(import.meta.dirname)

const bodyOf = (id) => operationOf(id).requestBody.content['application/json'].schema

const queryOf = (name) =>
  operationOf('search-opportunity').parameters.find((one) => one.name === name).schema

connectorSuite(folder)

void test('AC-18: the connector suite passes on @baori/connector-gohighlevel and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await assertFakeOffline(folder, connector, {
    ...fake,
    'search-contacts': () => fake['search-contacts']({ locationId: 'exampleLocation01' }),
    'search-opportunities': () =>
      fake['search-opportunities']({ location_id: 'exampleLocation01' }),
    'create-contact': () => fake['create-contact']({ locationId: 'exampleLocation01' }),
    'get-contact': () => fake['get-contact']({ contactId: 'exampleContact501' }),
    'update-contact': () => fake['update-contact']({ contactId: 'exampleContact501' }),
    'create-note': () => fake['create-note']({ contactId: 'exampleContact501', body: 'x' }),
    'add-tags': () => fake['add-tags']({ contactId: 'exampleContact501', tags: ['x'] }),
    'get-opportunity': () => fake['get-opportunity']({ id: 'exampleOpportunity801' }),
  })
})

void test('AC-41: a contact search reads one sub-account, at most 75 characters and never past 10,000 results', () => {
  const body = bodyOf('search-contacts-advanced')
  assert.deepEqual(body.required, ['locationId', 'pageLimit'])
  assert.equal(body.additionalProperties, false)
  assert.equal(body.properties.query.maxLength, 75)
  assert.equal(body.properties.page.maximum * body.properties.pageLimit.maximum, 10000)
  assert.equal(connector.tools['search-contacts'].query, true)
  assert.equal(queryOf('q').maxLength, 75)
  assert.equal(queryOf('limit').maximum, 100)
})

void test('AC-41: ids are plain words before they enter a path, so none reaches another address', () => {
  for (const [id, name] of [
    ['get-contact', 'contactId'],
    ['get-opportunity', 'id'],
  ]) {
    const { pattern } = operationOf(id).parameters.find((one) => one.name === name).schema
    const plain = new RegExp(pattern, 'u')
    for (const bad of ['../contacts', 'a/b', 'a?b=1', '', 'x'.repeat(65)]) {
      assert.equal(plain.test(bad), false, bad)
    }
    assert.equal(plain.test('ocQHyuzHvysMo5N5VsXc'), true)
  }
})

void test('AC-30: each write says that HighLevel takes no idempotency key, so a lost answer is never resent', () => {
  for (const name of ['create-contact', 'update-contact', 'create-note', 'add-tags']) {
    assert.deepEqual(connector.tools[name].idempotency, { accepted: false })
  }
})

void test('AC-41: update-contact never takes tags, which would replace them all, and every body is closed', () => {
  assert.equal(Object.hasOwn(bodyOf('update-contact').properties, 'tags'), false)
  for (const id of ['update-contact', 'create-contact', 'create-note', 'add-tags']) {
    assert.equal(bodyOf(id).additionalProperties, false, id)
  }
})
