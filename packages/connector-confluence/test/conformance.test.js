import assert from 'node:assert/strict'
import { test } from 'node:test'
import { dirname } from 'node:path'

import { connectorFindings, connectorSuite } from 'baori/connector'

import { connector } from '../index.js'

const folder = dirname(import.meta.dirname)

connectorSuite(folder)

void test('AC-18: @baori/connector-confluence is a suite 4 package the connector suite finds nothing in', async () => {
  assert.equal(connector.suite, 4)
  const findings = await connectorFindings(folder)
  assert.deepEqual(findings, [])
})
