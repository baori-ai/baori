import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import { connector } from '../index.js'
import { assertSuiteHolds, connectorPackage } from '../../../test/connectors/package-support.js'

const { folder } = connectorPackage(import.meta.dirname)

connectorSuite(folder)

void test('AC-1: the connector suite passes on @baori/connector-google-workspace and fails on a broken package', async () => {
  await assertSuiteHolds(folder, connector)
})
