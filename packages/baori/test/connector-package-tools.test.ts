import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections, ConnectorTool } from '@baori/contract'

import { committedTools } from '../src/connectors/committed-tools.js'
import { connectorAnswer, useAnswers } from '../src/connectors/fakes/answer.js'
import { classed } from '../src/connectors/package/package-tools.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { packageFiles, paymentsBlock, paymentsSpec } from './connectors/package-support.js'

const PAYMENTS = '@baori/connector-payments'
const connections: Connections = {
  format: 1,
  connections: {
    pay: { driver: 'payments', settings: {}, env: [] },
    other: { driver: 'http', settings: {}, env: [] },
  },
}
const made = (tools: Readonly<Record<string, ConnectorTool>>, name: string): ConnectorTool => {
  const tool = tools[name]
  assert.ok(tool !== undefined)
  return tool
}
const classOf = (schema: unknown, field: string): unknown =>
  (schema as { properties: Record<string, { dataClass?: string } | undefined> }).properties[field]
    ?.dataClass
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)
const tool = (change: Record<string, unknown>): Record<string, unknown> => {
  const block = paymentsBlock()
  const tools = block.tools as Record<string, Record<string, unknown>>
  return { ...block, tools: { 'retrieve-customer': { ...tools['retrieve-customer'], ...change } } }
}

void test('FR-49: a package gives only the tools its block declares, with their access and data classes', () =>
  within(packageFiles(PAYMENTS, paymentsBlock()), async (root) => {
    await Promise.resolve()
    const { tools } = committedTools(root, connections)
    assert.deepEqual(Object.keys(tools), ['pay/create-refund', 'pay/retrieve-customer'])
    const read = made(tools, 'pay/retrieve-customer')
    const write = made(tools, 'pay/create-refund')
    assert.deepEqual(
      [read.source, read.access, read.method, read.path],
      ['package', 'read', 'GET', '/customers/{customer}'],
    )
    assert.deepEqual([write.access, write.method], ['write', 'POST'])
    assert.deepEqual(classOf(read.output, 'email'), 'personal')
    assert.deepEqual(classOf(read.output, 'id'), 'public')
    assert.deepEqual(classOf(write.input, 'amount'), 'internal')
    assert.match(read.hash, /^sha256:/u)
    assert.deepEqual(committedTools(root, connections), committedTools(root, connections))
  }))

void test('a data class lands on the property of its name at any depth and nowhere else', () => {
  const schema = {
    type: 'object',
    properties: { id: true, list: { items: [{ properties: { id: { type: 'string' } } }] } },
  }
  assert.deepEqual(classed(schema, { id: 'public', toString: 'secret' }), {
    type: 'object',
    properties: {
      id: true,
      list: { items: [{ properties: { id: { type: 'string', dataClass: 'public' } } }] },
    },
  })
})

void test('AC-58: a package tool declared read on an operation that writes stops the build', async () => {
  const block = tool({ operation: 'deleteCustomer' })
  const message = await within(packageFiles(PAYMENTS, block), (root) =>
    refuses(
      later(() => committedTools(root, connections)),
      'connector-package-read',
    ),
  )
  assert.equal(
    message,
    'The connector package @baori/connector-payments cannot be used: it declares its tool ' +
      'retrieve-customer as a read, but the operation is a DELETE, and only GET and HEAD read. ' +
      'Install a version of the package that passes the connector suite, or ask its author.',
  )
})

void test('a package tool that names an operation its description does not hold stops the build', async () => {
  for (const spec of [paymentsSpec(), { openapi: '3.0.3', paths: {} }]) {
    const files = packageFiles(PAYMENTS, tool({ operation: 'gone' }), { spec })
    const message = await within(files, (root) =>
      refuses(
        later(() => committedTools(root, connections)),
        'connector-package-operation',
      ),
    )
    assert.match(message, /its tool retrieve-customer names the operation "gone"/u)
    assert.match(
      message,
      /It holds: (?:"retrieveCustomer", "deleteCustomer", "createRefund"|none)\./u,
    )
  }
})

void test('AC-60: on fakes a package tool answers from the fake of its package, given the input and nothing else', () =>
  within(packageFiles(PAYMENTS, paymentsBlock()), async (root) => {
    setToolTable(committedTools(root, connections))
    useAnswers(root)
    const before = process.env.PAYMENTS_API_KEY
    assert.deepEqual(await connectorAnswer('pay/retrieve-customer', { customer: 'cus_1' }), {
      output: { id: 'cus_1', email: 'person@example.com' },
      source: 'fake',
    })
    const fake = (await import(`${root}/node_modules/${PAYMENTS}/fake.js`)) as { seen: number[] }
    assert.equal(fake.seen[0], 1)
    assert.equal(process.env.PAYMENTS_API_KEY, before)
    setToolTable(undefined)
  }))

void test('a tool its fake does not answer, or a package that is gone, fails with a sentence', () =>
  within(packageFiles(PAYMENTS, paymentsBlock(), { fake: 'export default 1\n' }), async (root) => {
    setToolTable(committedTools(root, connections))
    useAnswers(root)
    const call = (): Promise<unknown> => later(() => connectorAnswer('pay/create-refund', {}))
    const message = await refuses(call(), 'connector-fake-missing')
    assert.match(message, /^The connector package @baori\/connector-payments cannot answer/u)
    useAnswers(`${root}/nowhere`)
    assert.match(await refuses(call(), 'connector-fake-missing'), /package pay cannot answer/u)
    setToolTable(undefined)
  }))

void test('AC-48: an answer the tool declares as a failure of the far side is a stated failure', () => {
  const block = paymentsBlock()
  const tools = block.tools as Record<string, Record<string, unknown>>
  const failed = { field: 'status', equals: 'refused', reason: 'id' }
  const changed = { ...tools, 'create-refund': { ...tools['create-refund'], failed } }
  return within(packageFiles(PAYMENTS, { ...block, tools: changed }), async (root) => {
    setToolTable(committedTools(root, connections))
    useAnswers(root)
    const sent = await connectorAnswer('pay/create-refund', { amount: 5 })
    assert.deepEqual(sent.output, { id: 're_1', status: 'ok' })
    const message = await refuses(
      later(() => connectorAnswer('pay/create-refund', { amount: 0 })),
      'connector-far-side-failed',
    )
    assert.equal(
      message,
      'pay/create-refund failed: the far side answered that it did not do it, in its own ' +
        'word, which is not trusted: "re_1". Nothing was done.',
    )
    setToolTable(undefined)
  })
})
