import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { packageSettings } from '../src/connectors/package/package-connection.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'telegram-tools.json')
const folder = join(repo, 'packages', 'connector-telegram')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const built = (): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('telegram', { name: '@baori/connector-telegram', folder, block }, {}),
  )
const inputOf = (tool: ConnectorTool | undefined): { properties: object } =>
  tool?.input as { properties: object }

void test('AC-44: the Go live proofs run the two Telegram tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 2)
})

void test('AC-30: the send is a POST write with no idempotency key and the chat read a GET read', () => {
  const tools = built()
  const send = tools['telegram/send-message']
  assert.equal(send?.access, 'write')
  assert.equal(send.method, 'POST')
  assert.equal(send.path, '/sendMessage')
  assert.equal(send.request?.idempotency, undefined)
  assert.deepEqual(Object.keys(inputOf(send).properties), ['chat_id', 'text', 'parse_mode'])
  const read = tools['telegram/get-chat']
  assert.equal(read?.access, 'read')
  assert.equal(read.method, 'GET')
  assert.equal(read.path, '/getChat')
  assert.deepEqual(Object.keys(inputOf(read).properties), ['chat_id'])
})

void test('AC-24: a Telegram connection reads only its key setting, which the guard puts in the address', () => {
  const spec = packageSettings(block)
  assert.equal(spec.driver, 'telegram')
  assert.deepEqual(block.signIn, { kind: 'key', path: true, prefix: 'bot' })
  for (const { path = '' } of Object.values(built()))
    assert.equal(path.includes('bot'), false, path)
})
