import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import { committedTools } from '../src/connectors/committed-tools.js'
import { narrowed, unknownRequired } from '../src/connectors/package/package-tools.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { packageFiles, paymentsBlock } from './connectors/package-support.js'

const PAYMENTS = '@baori/connector-payments'
const connections: Connections = {
  format: 1,
  connections: { pay: { driver: 'payments', settings: {}, env: [] } },
}
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)
const requiring = (required: readonly string[]): Record<string, unknown> => {
  const block = paymentsBlock()
  const tools = block.tools as Record<string, Record<string, unknown>>
  return { ...block, tools: { 'create-refund': { ...tools['create-refund'], required } } }
}

void test('AC-48: a package tool that names required input fields gets them in its input schema', () =>
  within(packageFiles(PAYMENTS, requiring(['charge'])), async (root) => {
    await Promise.resolve()
    const narrow = committedTools(root, connections).tools['pay/create-refund']
    assert.deepEqual((narrow?.input as { required?: string[] }).required, ['charge'])
  }))

void test('AC-48: a package tool with no required list keeps the input of its operation', () =>
  within(packageFiles(PAYMENTS, paymentsBlock()), async (root) => {
    await Promise.resolve()
    const plain = committedTools(root, connections).tools['pay/create-refund']
    assert.equal((plain?.input as { required?: string[] }).required, undefined)
  }))

void test('AC-48: a required field the operation does not take stops the build, naming the tool and the field', () =>
  within(packageFiles(PAYMENTS, requiring(['thread'])), async (root) => {
    const message = await refuses(
      later(() => committedTools(root, connections)),
      'connector-package-bad',
    )
    assert.match(
      message,
      /tool create-refund requires the input field thread, which its operation/u,
    )
  }))

void test('a required list adds to what the operation requires, sorted, and never removes a field', () => {
  const input = { type: 'object', required: ['text'], properties: { text: {}, thread: {} } }
  assert.deepEqual(narrowed(input, ['thread', 'text']), { ...input, required: ['text', 'thread'] })
  assert.equal(narrowed(input), input)
  assert.equal(narrowed(true, ['thread']), true)
  assert.equal(unknownRequired(input, ['thread']), undefined)
  assert.equal(unknownRequired(input, ['text', 'gone']), 'gone')
  assert.equal(unknownRequired({}, ['gone']), 'gone')
  assert.equal(unknownRequired(input), undefined)
})
