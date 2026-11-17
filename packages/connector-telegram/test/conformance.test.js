import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import * as support from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const telegram = support.connectorPackage(import.meta.dirname)
const { spec, operationOf, folder } = telegram
connectorSuite(folder)

const sendBody = () => operationOf('send-message').requestBody.content['application/json'].schema
const chatParameter = () => operationOf('get-chat').parameters[0]
const matches = (schema, value) => new RegExp(schema.pattern, 'u').test(value)

void test('AC-18: the connector suite passes on @baori/connector-telegram and fails on a broken package', async () => {
  await support.assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await support.assertFakeOffline(folder, connector, {
    ...fake,
    'send-message': () => fake['send-message']({ chat_id: '1111111', text: 'On its way.' }),
    'get-chat': () => fake['get-chat']({ chat_id: '@orderhelp' }),
  })
})

void test('AC-27: every call goes to api.telegram.org with no token in any described path', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.telegram.org'],
  )
  assert.deepEqual(Object.keys(spec.paths), ['/sendMessage', '/getChat'])
  assert.deepEqual(Object.keys(spec.paths['/sendMessage']), ['post'])
  assert.deepEqual(Object.keys(spec.paths['/getChat']), ['get'])
  for (const path of Object.keys(spec.paths)) assert.equal(path.includes('bot'), false, path)
})

void test('AC-30: a send names one chat, a bounded text and at most a known parse mode', () => {
  const { properties } = sendBody()
  assert.equal(properties.text.minLength, 1)
  assert.equal(properties.text.maxLength, 4096)
  assert.deepEqual(properties.parse_mode.enum, ['MarkdownV2', 'HTML'])
  assert.deepEqual(sendBody().required, ['chat_id', 'text'])
  for (const schema of [properties.chat_id, chatParameter().schema]) {
    for (const good of ['1111111', '-1001234567890', '@orderhelp'])
      assert.equal(matches(schema, good), true, good)
    for (const bad of ['', '0', '@ab', '1/../getMe', '1?x=1', 'orderhelp', '@order help'])
      assert.equal(matches(schema, bad), false, bad)
  }
})

void test("AC-30: each tool takes only its own fields, so no tool can do another tool's work", () => {
  assert.equal(sendBody().additionalProperties, false)
  assert.deepEqual(Object.keys(sendBody().properties), ['chat_id', 'text', 'parse_mode'])
  for (const media of ['photo', 'document', 'reply_markup', 'entities', 'business_connection_id'])
    assert.equal(support.propertiesOf(sendBody()).includes(media), false, media)
  assert.equal(operationOf('get-chat').requestBody, undefined)
  assert.deepEqual(
    operationOf('get-chat').parameters.map(({ name, in: where }) => `${where}:${name}`),
    ['query:chat_id'],
  )
})
