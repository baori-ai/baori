import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings, connectorSuite } from 'baori/connector'

import { connector } from '../index.js'

const folder = join(import.meta.dirname, '..')
const broken = join(folder, '..', 'baori', 'test', '__fixtures__', 'connector-packages')

connectorSuite(folder)

void test('AC-1: the connector suite passes on @baori/connector-google-workspace and fails on a broken package', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  assert.equal(connector.suite, 3)
  for (const name of ['write-unmarked', 'no-fake', 'host-undeclared']) {
    assert.notDeepEqual(await connectorFindings(join(broken, name)), [], name)
  }
})
