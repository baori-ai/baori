import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import * as support from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const s3 = support.connectorPackage(import.meta.dirname)
const { spec, operationOf, folder } = s3
connectorSuite(folder)

const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)
const parameterOf = (tool, name) => operationOf(tool).parameters.find((one) => one.name === name)
const matches = (schema, value) => new RegExp(schema.pattern, 'u').test(value)

void test('AC-18: the connector suite passes on @baori/connector-s3 and fails on a broken package', async () => {
  await support.assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await support.assertFakeOffline(folder, connector, fake)
})

void test('AC-66: every call goes to the one host the connection names, and none deletes or touches the bucket', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://{site}'],
  )
  assert.deepEqual(Object.entries(spec.paths).flatMap(callsOf).sort(), [
    'GET /{Bucket}',
    'GET /{Bucket}/{Key}',
    'HEAD /{Bucket}/{Key}',
    'PUT /{Bucket}/{Key}',
  ])
  for (const item of Object.values(spec.paths)) assert.equal(Object.hasOwn(item, 'delete'), false)
})

void test('AC-29: a key that climbs, starts at the root, holds a backslash or an encoded dot never fits', () => {
  for (const tool of ['get-object', 'head-object', 'put-object']) {
    const { schema } = parameterOf(tool, 'Key')
    for (const good of ['reports/2026/november.csv', '.env', 'a..b', 'folder/'])
      assert.equal(matches(schema, good), true, `${tool} ${good}`)
    for (const bad of [
      '',
      '../other-bucket/x',
      'reports/../../x',
      '/other-bucket/x',
      '%2e%2e/x',
      'a\\b',
      'a//b',
      '.',
      'a/./b',
      's3://other-bucket/x',
      'a\u0000b',
    ])
      assert.equal(matches(schema, bad), false, `${tool} ${bad}`)
    assert.equal(schema.maxLength, 1024)
  }
})

void test('AC-66: the list reads ListObjectsV2 at most 1000 keys, and get never reads an object as JSON', () => {
  const list = Object.fromEntries(
    operationOf('list-objects').parameters.map((one) => [one.name, one.schema]),
  )
  assert.equal(list['list-type'].const, '2')
  assert.equal(list['max-keys'].maximum, 1000)
  assert.equal(
    parameterOf('get-object', 'response-content-type').schema.const,
    'application/octet-stream',
  )
  const put = operationOf('put-object').requestBody.content['text/plain'].schema
  assert.equal(put.maxLength, 1048576)
})
