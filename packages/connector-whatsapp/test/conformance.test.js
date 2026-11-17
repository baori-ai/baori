import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import * as support from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const { spec, operationOf, folder } = support.connectorPackage(import.meta.dirname)
const body = (tool) => operationOf(tool).requestBody.content['application/json'].schema
const TOOLS = ['send-text', 'send-template', 'mark-read']
const matches = (schema, value) => new RegExp(schema.pattern, 'u').test(value)

connectorSuite(folder)

void test('AC-18: the connector suite passes on @baori/connector-whatsapp and fails on a broken package', async () => {
  await support.assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await support.assertFakeOffline(folder, connector, {
    ...fake,
    'send-text': () => fake['send-text']({ to: '16505551234', text: { body: 'On its way.' } }),
    'send-template': () =>
      fake['send-template']({
        to: '16505551234',
        template: { name: 'order_update', language: { code: 'en_US' } },
      }),
    'mark-read': () =>
      fake['mark-read']({
        message_id: 'wamid.HBgLMTY1MDU1NTEyMzQVAgASGBQzQTRBNjU5OUFFRTAzODEwMTQ0RgA=',
      }),
  })
})

void test('AC-27: every call is one POST to Graph API v26.0 on graph.facebook.com under one number', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://graph.facebook.com/v26.0'],
  )
  assert.deepEqual(Object.keys(spec.paths), [
    '/{phone_number_id}/messages#text',
    '/{phone_number_id}/messages#template',
    '/{phone_number_id}/messages#read',
  ])
  for (const item of Object.values(spec.paths)) assert.deepEqual(Object.keys(item), ['post'])
  const number = operationOf('send-text').parameters[0].schema
  for (const bad of ['../me', '1065/x', '1065?a=1', '', 'me']) {
    assert.equal(matches(number, bad), false, bad)
  }
  assert.equal(matches(number, '106540352242922'), true)
})

void test('AC-30: a message goes to one person, as text or an approved template, and never names a media address', () => {
  const text = body('send-text').properties
  const template = body('send-template').properties
  assert.deepEqual(text.recipient_type.enum, ['individual'])
  assert.equal(text.type.const, 'text')
  assert.equal(template.type.const, 'template')
  assert.equal(text.text.properties.body.maxLength, 4096)
  const component = template.template.properties.components.items
  assert.deepEqual(component.properties.parameters.items.properties.type.enum, ['text'])
  for (const tool of TOOLS) {
    for (const media of ['link', 'image', 'video', 'audio', 'document', 'sticker']) {
      assert.equal(support.propertiesOf(body(tool)).includes(media), false, media)
    }
  }
  for (const bad of ['+16505551234', '0650555', '1650555123456789', 'group-1'])
    assert.equal(matches(text.to, bad), false, bad)
  const read = body('mark-read').properties
  assert.equal(matches(read.message_id, 'wamid.HBg/x+='), true)
  assert.equal(matches(read.message_id, 'wamid.x y'), false)
  assert.equal(read.status.const, 'read')
})

void test("AC-30: each tool takes only its own fields, so no tool can do another tool's work", () => {
  const own = {
    'send-text': ['messaging_product', 'recipient_type', 'to', 'type', 'text'],
    'send-template': ['messaging_product', 'recipient_type', 'to', 'type', 'template'],
    'mark-read': ['messaging_product', 'status', 'message_id'],
  }
  for (const tool of TOOLS) {
    const schema = body(tool)
    assert.equal(schema.additionalProperties, false, tool)
    assert.deepEqual(Object.keys(schema.properties), own[tool], tool)
  }
  assert.deepEqual(body('mark-read').required, ['messaging_product', 'status', 'message_id'])
})
