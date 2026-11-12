import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkConnector, type ConnectorMetadata } from '@baori/contract'

import { rules } from '../src/connector/index.js'
import { connectorPackages, sourceProblem } from '../src/connectors/package/registry.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { installedFiles, paymentsBlock } from './connectors/package-support.js'
import { findingsWith } from './connectors/suite-support.js'

const PAYMENTS = '@baori/connector-payments'
const NAME = '@baori/connector-sound'

const changes = (tool: string, marker: string) => ({
  tool,
  marker,
  next: 'next',
  items: 'notes',
  id: 'id',
  deleted: 'deleted',
})
const metadata = (block: Record<string, unknown>): ConnectorMetadata => {
  const checked = checkConnector(block)
  assert.ok(checked.ok)
  return checked.value
}
const source = (read: string, id = 'id', listing = read) => ({
  changes: changes(listing, 'id'),
  read: { tool: read, id },
})

void test('FR-13: a package whose source names its own read tools passes the suite', async () => {
  const findings = await findingsWith({
    block: (block) => ({ ...block, source: source('get-note') }),
  })
  assert.deepEqual(findings, [])
})

void test('FR-13: a source naming a write tool or a tool the package lacks is a wrong shape', async () => {
  for (const [tool, said] of [
    ['create-note', 'its source names the tool create-note, which is not a read tool'],
    ['gone', 'its source names the tool gone, which is not a read tool'],
  ] as const) {
    const findings = await findingsWith({ block: (block) => ({ ...block, source: source(tool) }) })
    assert.deepEqual(
      findings.map(({ rule }) => rule),
      [rules.shape],
    )
    assert.match(findings[0]?.sentence ?? '', new RegExp(said, 'u'))
  }
})

void test('FR-13: a source naming an input field its operation does not take names the tool and the field', async () => {
  const findings = await findingsWith({
    block: (block) => ({ ...block, source: source('get-note', 'fileId') }),
  })
  assert.deepEqual(
    findings.map(({ sentence }) => sentence),
    [
      `${NAME}, tool get-note: wrong shape: its source names the input field fileId, which ` +
        "the operation of get-note does not take. Name a field of the operation's input.",
    ],
  )
})

void test('FR-13: the registry reads the source of a package and stops on one it cannot use', async () => {
  const listing = { ...paymentsBlock(), source: source('retrieve-customer') }
  assert.equal(sourceProblem(metadata(listing)), undefined)
  assert.equal(sourceProblem(metadata(paymentsBlock())), undefined)
  const writes = { ...paymentsBlock(), source: source('retrieve-customer', 'id', 'create-refund') }
  const message = await within(installedFiles({ [PAYMENTS]: writes }), (root) =>
    refuses(
      Promise.resolve().then(() => connectorPackages(root)),
      'connector-package-bad',
    ),
  )
  assert.match(message, /its source names the tool create-refund, which is not a read tool/u)
  const read = await within(installedFiles({ [PAYMENTS]: listing }), (root) =>
    Promise.resolve(connectorPackages(root)),
  )
  assert.deepEqual(read[0]?.block.source?.read, { tool: 'retrieve-customer', id: 'id' })
})
