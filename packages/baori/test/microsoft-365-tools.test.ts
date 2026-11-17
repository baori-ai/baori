import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(
  repo,
  'runtime',
  'internal',
  'connector',
  'testdata',
  'microsoft-365-tools.json',
)
const folder = join(repo, 'packages', 'connector-microsoft-365')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('outlook', { name: '@baori/connector-microsoft-365', folder, block }),
  )

void test('AC-44: the Go live proofs run the five Microsoft 365 tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 5)
})

void test('AC-41: the reads are GETs, the writes are POSTs, and the search composes a quoted $search', () => {
  const tools = built()
  for (const name of ['search-messages', 'read-message', 'list-events']) {
    assert.equal(tools[`outlook/${name}`]?.access, 'read', name)
  }
  for (const name of ['send-message', 'create-event']) {
    assert.equal(tools[`outlook/${name}`]?.access, 'write', name)
  }
  const search = tools['outlook/search-messages']?.request
  assert.equal(search?.compose?.param, '$search')
  assert.equal(search.compose.quoted, true)
  assert.deepEqual(tools['outlook/create-event']?.request?.idempotency, { field: 'transactionId' })
})
