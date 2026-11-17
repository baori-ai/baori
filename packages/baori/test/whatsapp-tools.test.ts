import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { accountSettings } from '../src/connectors/package/package-allow.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'whatsapp-tools.json')
const folder = join(repo, 'packages', 'connector-whatsapp')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const account = '106540352242922'
const built = (settings: Record<string, unknown> = { account }): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('whatsapp', { name: '@baori/connector-whatsapp', folder, block }, settings),
  )
const inputOf = (tool: ConnectorTool | undefined): { required: string[]; properties: object } =>
  tool?.input as { required: string[]; properties: object }

void test('AC-44: the Go live proofs run the three WhatsApp tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 3)
})

void test('AC-30: the three tools are POST writes on one call, each requiring its own fields, with no key', () => {
  const tools = built()
  const wants: Record<string, string[]> = {
    'send-text': ['text', 'to', 'type'],
    'send-template': ['template', 'to', 'type'],
    'mark-read': ['message_id', 'status'],
  }
  for (const [name, fields] of Object.entries(wants)) {
    const tool = tools[`whatsapp/${name}`]
    assert.equal(tool?.access, 'write', name)
    assert.equal(tool.method, 'POST', name)
    assert.equal(tool.path, '/{phone_number_id}/messages', name)
    assert.equal(tool.request?.idempotency, undefined, name)
    for (const field of fields) assert.ok(inputOf(tool).required.includes(field), field)
  }
})

void test('AC-41: every tool sends only from the number its connection names', () => {
  assert.deepEqual(accountSettings(block), ['account'])
  const free = built({})
  for (const [name, tool] of Object.entries(built())) {
    const open = (inputOf(free[name]).properties as Record<string, object>).phone_number_id
    const fixed = (inputOf(tool).properties as Record<string, object>).phone_number_id
    assert.equal(Object.hasOwn(open ?? {}, 'const'), false, name)
    assert.deepEqual(fixed, { ...open, const: account, default: account }, name)
  }
})
