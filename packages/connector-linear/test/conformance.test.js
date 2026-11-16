import assert from 'node:assert/strict'
import { test } from 'node:test'
import { dirname } from 'node:path'

import { connectorFindings, connectorSuite } from 'baori/connector'

import { connector } from '../index.js'

const packageFolder = dirname(import.meta.dirname)

connectorSuite(packageFolder)

void test('AC-18: @baori/connector-linear passes the version 4 connector suite with no finding', async () => {
  assert.equal(connector.suite, 4)
  assert.deepEqual(await connectorFindings(packageFolder), [])
})
