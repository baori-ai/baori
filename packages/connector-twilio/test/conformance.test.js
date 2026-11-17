import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import {
  assertFakeOffline,
  assertSuiteHolds,
  connectorPackage,
} from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const { folder, operationOf, spec } = connectorPackage(import.meta.dirname)

connectorSuite(folder)

const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)

const parameter = (id, name) => operationOf(id).parameters.find((one) => one.name === name)

void test('AC-18: the connector suite passes on @baori/connector-twilio and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await assertFakeOffline(folder, connector, {
    ...fake,
    'send-sms': () =>
      fake['send-sms']({ To: '+14017122661', From: '+15558675310', Body: 'On its way.' }),
  })
})

void test('AC-27: every call goes to the 2010-04-01 API on api.twilio.com under one account', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.twilio.com/2010-04-01'],
  )
  assert.deepEqual(Object.entries(spec.paths).flatMap(callsOf).sort(), [
    'GET /Accounts/{AccountSid}/Messages.json',
    'GET /Accounts/{AccountSid}/Messages/{Sid}.json',
    'POST /Accounts/{AccountSid}/Messages.json',
  ])
})

void test('AC-41: the account and message SIDs are plain ids, so no path can be widened', () => {
  const ids = [
    ['get-message', 'AccountSid', 'AC'],
    ['list-messages', 'AccountSid', 'AC'],
    ['send-sms', 'AccountSid', 'AC'],
    ['get-message', 'Sid', 'SM'],
  ]
  const hex = '0123456789abcdef0123456789abcdef'
  for (const [id, name, prefix] of ids) {
    const plain = new RegExp(parameter(id, name).schema.pattern, 'u')
    for (const bad of [
      '../Calls',
      `${prefix}${hex}/x`,
      `${prefix}${hex}?a=1`,
      prefix,
      `XX${hex}`,
    ]) {
      assert.equal(plain.test(bad), false, `${id} ${name} ${bad}`)
    }
    assert.equal(plain.test(`${prefix}${hex}`), true, id)
  }
})

void test('AC-41: a list reads at most fifty messages a page, filtered by plain numbers and a day', () => {
  assert.equal(parameter('list-messages', 'PageSize').schema.maximum, 50)
  const phone = new RegExp(parameter('list-messages', 'To').schema.pattern, 'u')
  for (const bad of ['14017122661', '+1 401', '+0123456', 'client:alice'])
    assert.equal(phone.test(bad), false, bad)
  assert.equal(phone.test('+14017122661'), true)
})

void test('AC-30: an SMS takes only its numbers and text, as a form, and never a callback or media address', () => {
  const body =
    operationOf('send-sms').requestBody.content['application/x-www-form-urlencoded'].schema
  assert.equal(body.additionalProperties, false)
  assert.deepEqual(Object.keys(body.properties), ['To', 'From', 'Body'])
  assert.deepEqual(body.required, ['To', 'From', 'Body'])
  assert.equal(body.properties.Body.maxLength, 1600)
  assert.deepEqual(Object.keys(operationOf('send-sms').responses), ['201'])
})
