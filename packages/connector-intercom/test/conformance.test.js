import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings, connectorSuite } from 'baori/connector'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')

connectorSuite(folder)

void test('AC-18: the connector suite of version 4 passes on @baori/connector-intercom', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 4)
})
