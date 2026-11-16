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

const contactParameter = (name) =>
  connectorPackage(import.meta.dirname)
    .operationOf('get-contact')
    .parameters.find((one) => one.name === name).schema
const { folder } = connectorPackage(import.meta.dirname)

connectorSuite(folder)

void test('AC-18: the connector suite passes on @baori/connector-perspective and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})

void test('AC-40: the tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await assertFakeOffline(folder, connector, {
    'get-contact': () =>
      fake['get-contact']({ funnelId: 'fnl_example01', contactId: 'cnt_example501' }),
  })
})

void test('AC-41: both ids are plain words before they enter a path, so none reaches another address', () => {
  for (const name of ['funnelId', 'contactId']) {
    const { pattern } = contactParameter(name)
    const plain = new RegExp(pattern, 'u')
    for (const bad of ['../contacts', 'a/b', 'a?b=1', '', 'x'.repeat(65)]) {
      assert.equal(plain.test(bad), false, bad)
    }
    assert.equal(plain.test('cnt_abc123'), true)
  }
})
