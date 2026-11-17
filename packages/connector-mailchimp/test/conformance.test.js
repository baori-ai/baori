import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import * as support from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const mailchimp = support.connectorPackage(import.meta.dirname)
const { spec, operationOf, folder } = mailchimp
connectorSuite(folder)

const ROBIN = 'robin.example@example.com'
const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)
const bodyOf = (tool) => operationOf(tool).requestBody?.content['application/json'].schema
const parameterOf = (tool, name) => operationOf(tool).parameters.find((one) => one.name === name)
const matches = (schema, value) => new RegExp(schema.pattern, 'u').test(value)

void test('AC-18: the connector suite passes on @baori/connector-mailchimp and fails on a broken package', async () => {
  await support.assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await support.assertFakeOffline(folder, connector, {
    ...fake,
    'get-member': () => fake['get-member']({ subscriber_hash: ROBIN }),
    'upsert-member': () =>
      fake['upsert-member']({
        subscriber_hash: ROBIN,
        email_address: ROBIN,
        status_if_new: 'pending',
      }),
    'tag-member': () =>
      fake['tag-member']({
        subscriber_hash: fake['get-member']({ subscriber_hash: ROBIN }).id,
        tags: [{ name: 'customer', status: 'active' }],
      }),
  })
})

void test('AC-27: every call goes to 3.0 on the data centre host the connection names, and none sends a campaign', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://{site}/3.0'],
  )
  assert.deepEqual(Object.entries(spec.paths).flatMap(callsOf).sort(), [
    'GET /campaigns',
    'GET /lists/{list_id}',
    'GET /lists/{list_id}/members/{subscriber_hash}',
    'POST /lists/{list_id}/members/{subscriber_hash}/tags',
    'PUT /lists/{list_id}/members/{subscriber_hash}',
  ])
  for (const path of Object.keys(spec.paths))
    assert.equal(/actions|send|test/u.test(path), false, path)
})

void test('AC-41: a list id and a member can never name another path, and tags take only the hash', () => {
  for (const tool of ['get-list', 'get-member', 'upsert-member', 'tag-member']) {
    const { schema } = parameterOf(tool, 'list_id')
    assert.equal(matches(schema, 'a6b5da1054'), true, tool)
    for (const bad of ['', 'a6b5/../x', 'a6b5?x=1', 'A6B5 DA'])
      assert.equal(matches(schema, bad), false, bad)
  }
  const either = parameterOf('get-member', 'subscriber_hash').schema
  for (const good of [ROBIN, 'robin+news@shop.example.co.uk', '52a049bc29ad102b1aa81cb43d668f62'])
    assert.equal(matches(either, good), true, good)
  for (const bad of [
    '',
    'robin',
    'a@b/../x.com',
    'robin@example.com?x=1',
    'robin @example.com',
    '0D9E',
  ])
    assert.equal(matches(either, bad), false, bad)
  assert.deepEqual(parameterOf('upsert-member', 'subscriber_hash').schema, either)
  const hash = parameterOf('tag-member', 'subscriber_hash').schema
  assert.equal(matches(hash, '52a049bc29ad102b1aa81cb43d668f62'), true)
  assert.equal(matches(hash, ROBIN), false)
  assert.equal(parameterOf('list-campaigns', 'count').schema.maximum, 100)
})

void test("AC-30: each tool takes only its own fields, so no tool can do another tool's work", () => {
  const own = {
    'get-list': ['path:list_id'],
    'get-member': ['path:list_id', 'path:subscriber_hash'],
    'upsert-member': ['path:list_id', 'path:subscriber_hash'],
    'tag-member': ['path:list_id', 'path:subscriber_hash'],
    'list-campaigns': [
      'count',
      'offset',
      'status',
      'type',
      'list_id',
      'since_send_time',
      'before_send_time',
      'sort_field',
      'sort_dir',
    ].map((name) => `query:${name}`),
  }
  for (const [tool, wanted] of Object.entries(own)) {
    const named = operationOf(tool).parameters.map(({ name, in: where }) => `${where}:${name}`)
    assert.deepEqual(named, wanted, tool)
  }
  for (const tool of ['get-list', 'get-member', 'list-campaigns'])
    assert.equal(bodyOf(tool), undefined, tool)
})

void test("AC-30: the upsert and tag bodies hold only their own fields, so neither does the other's work", () => {
  const upsert = bodyOf('upsert-member')
  assert.equal(upsert.additionalProperties, false)
  assert.deepEqual(Object.keys(upsert.properties), [
    'email_address',
    'status_if_new',
    'status',
    'merge_fields',
    'language',
    'email_type',
  ])
  assert.deepEqual(upsert.required, ['email_address', 'status_if_new'])
  assert.equal(upsert.properties.status.enum.includes('cleaned'), false)
  const tags = bodyOf('tag-member')
  assert.equal(tags.additionalProperties, false)
  assert.deepEqual(Object.keys(tags.properties), ['tags'])
  assert.equal(tags.properties.tags.maxItems, 10)
  assert.equal(tags.properties.tags.items.additionalProperties, false)
  for (const wider of ['tags', 'interests', 'marketing_permissions', 'ip_signup', 'vip'])
    assert.equal(Object.hasOwn(upsert.properties, wider), false, wider)
  for (const wider of ['email_address', 'status', 'merge_fields', 'is_syncing'])
    assert.equal(Object.hasOwn(tags.properties, wider), false, wider)
})
