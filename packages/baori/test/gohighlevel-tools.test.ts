import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'gohighlevel-tools.json')
const folder = join(repo, 'packages', 'connector-gohighlevel')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): readonly (readonly [string, ConnectorTool])[] =>
  toolsOfPackage('gohighlevel', { name: '@baori/connector-gohighlevel', folder, block })

void test('AC-44: the Go live proofs run the eight GoHighLevel tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, Object.fromEntries(built()))
  assert.equal(Object.keys(held.tools).length, 8)
})

void test('AC-41: the contact search is a read the build lets query, and every write is a write', () => {
  const tools = Object.fromEntries(built())
  const search = tools['gohighlevel/search-contacts']
  assert.equal(search?.access, 'read')
  assert.equal(search.method, 'POST')
  for (const name of ['create-contact', 'update-contact', 'create-note', 'add-tags']) {
    assert.equal(tools[`gohighlevel/${name}`]?.access, 'write', name)
  }
})
