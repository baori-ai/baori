import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'mollie-tools.json')
const folder = join(repo, 'packages', 'connector-mollie')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(toolsOfPackage('mollie', { name: '@baori/connector-mollie', folder, block }))

void test('AC-44: the Go live proofs run the five Mollie tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 5)
})

void test('AC-47: the four reads are GETs and the refund is a POST write that sends its idempotency key', () => {
  const tools = built()
  for (const name of ['get-payment', 'list-payments', 'list-refunds', 'get-customer']) {
    const tool = tools[`mollie/${name}`]
    assert.equal(tool?.access, 'read', name)
    assert.equal(tool.method, 'GET', name)
  }
  const refund = tools['mollie/create-refund']
  assert.equal(refund?.access, 'write')
  assert.equal(refund.method, 'POST')
  assert.equal(refund.path, '/payments/{paymentId}/refunds')
  assert.deepEqual(refund.request?.idempotency, { header: 'Idempotency-Key' })
})
