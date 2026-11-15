import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'zendesk-tools.json')
const folder = join(repo, 'packages', 'connector-zendesk')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori

void test('AC-13: the Go live proofs run the five Zendesk tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  const built = toolsOfPackage('zendesk-tickets', {
    name: '@baori/connector-zendesk',
    folder,
    block,
  })
  assert.deepEqual(held.tools, Object.fromEntries(built))
  assert.equal(Object.keys(held.tools).length, 5)
})

void test('AC-16: the search tool composes its query, and no plain query field is open to the agent', () => {
  const built = toolsOfPackage('zendesk-tickets', {
    name: '@baori/connector-zendesk',
    folder,
    block,
  })
  const found = built.find(([grant]) => grant === 'zendesk-tickets/search-tickets')
  assert.ok(found)
  const [, search] = found
  assert.equal(search.request?.compose?.first, 'type:ticket')
  const input = search.input as {
    properties: Record<string, unknown>
    additionalProperties: unknown
  }
  assert.equal(Object.hasOwn(input.properties, 'query'), false)
})
