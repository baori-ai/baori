import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'woocommerce-tools.json')
const folder = join(repo, 'packages', 'connector-woocommerce')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('woocommerce', { name: '@baori/connector-woocommerce', folder, block }),
  )

void test('AC-44: the Go live proofs run the five WooCommerce tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 5)
})

void test('AC-41: the four reads are GETs on the store and the order note is a POST write', () => {
  const tools = built()
  for (const name of ['get-order', 'search-orders', 'get-customer', 'get-product']) {
    const tool = tools[`woocommerce/${name}`]
    assert.equal(tool?.access, 'read', name)
    assert.equal(tool.method, 'GET', name)
  }
  const note = tools['woocommerce/add-order-note']
  assert.equal(note?.access, 'write')
  assert.equal(note.method, 'POST')
  assert.equal(note.path, '/orders/{id}/notes')
})
