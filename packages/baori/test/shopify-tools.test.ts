import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'shopify-tools.json')
const folder = join(repo, 'packages', 'connector-shopify')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(toolsOfPackage('shopify', { name: '@baori/connector-shopify', folder, block }))

void test('AC-44: the Go live proofs run the five Shopify tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 5)
})

void test('AC-41: the four GraphQL reads are reads the build lets post, and adding tags is a write', () => {
  const tools = built()
  for (const name of ['get-order', 'search-orders', 'get-customer', 'get-product']) {
    const tool = tools[`shopify/${name}`]
    assert.equal(tool?.access, 'read', name)
    assert.equal(tool.method, 'POST', name)
    assert.match(tool.path ?? '', /^\/graphql\.json#/u, name)
  }
  assert.equal(tools['shopify/add-order-tags']?.access, 'write')
})
