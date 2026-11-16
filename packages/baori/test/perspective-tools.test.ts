import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'perspective-tools.json')
const folder = join(repo, 'packages', 'connector-perspective')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): readonly (readonly [string, ConnectorTool])[] =>
  toolsOfPackage('perspective', { name: '@baori/connector-perspective', folder, block })

void test('AC-44: the Go live proofs run the one Perspective tool exactly as the build makes it', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, Object.fromEntries(built()))
  assert.deepEqual(Object.keys(held.tools), ['perspective/get-contact'])
})

void test('AC-41: get-contact is a GET read whose two ids go in the path and whose answer is classed', () => {
  const tool = Object.fromEntries(built())['perspective/get-contact']
  assert.equal(tool?.access, 'read')
  assert.equal(tool.method, 'GET')
  assert.deepEqual(tool.request?.in, { funnelId: 'path', contactId: 'path' })
})
