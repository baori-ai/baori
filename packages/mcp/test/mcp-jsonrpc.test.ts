import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  answerLine,
  errorCodes,
  LineSplitter,
  maxLineBytes,
  RpcError,
  type Method,
} from '../src/jsonrpc.ts'

const methods = new Map<string, Method>([
  ['echo', (params) => params],
  ['bad', () => Promise.reject(new RpcError(errorCodes.invalidParams, 'No good.'))],
  ['boom', () => Promise.reject(new Error('secret-detail'))],
])

const say = async (message: unknown): Promise<Record<string, unknown> | undefined> => {
  const reply = await answerLine(JSON.stringify(message), methods)
  return reply === undefined ? undefined : (JSON.parse(reply) as Record<string, unknown>)
}

// @obligation UE-36
void test('UE-36: a request gets its result under the same id, and a notification gets nothing', async () => {
  assert.deepEqual(await say({ jsonrpc: '2.0', id: 7, method: 'echo', params: { a: 1 } }), {
    jsonrpc: '2.0',
    id: 7,
    result: { a: 1 },
  })
  assert.equal(await say({ jsonrpc: '2.0', method: 'echo' }), undefined)
  assert.equal(await say({ jsonrpc: '2.0', method: 'nothing' }), undefined)
  assert.equal(await say({ jsonrpc: '2.0', method: 'boom' }), undefined)
})

// @obligation UE-36
// @obligation AC-50
void test('UE-36: an unknown method answers -32601 and a bad call answers its own code', async () => {
  const unknown = await say({ jsonrpc: '2.0', id: 'a', method: 'nothing' })
  assert.equal((unknown?.error as { code: number }).code, -32601)
  const refused = await say({ jsonrpc: '2.0', id: 1, method: 'bad' })
  assert.deepEqual(refused?.error, { code: -32602, message: 'No good.' })
})

// @obligation UE-36
void test('UE-36: a failure inside a method is a plain error that repeats none of its detail', async () => {
  const reply = await say({ jsonrpc: '2.0', id: 1, method: 'boom' })
  assert.equal((reply?.error as { code: number }).code, -32603)
  assert.doesNotMatch(JSON.stringify(reply), /secret-detail/u)
})

// @obligation UE-36
void test('UE-36: lines that are not requests are refused with the standard codes', async () => {
  const parse = JSON.parse((await answerLine('{nope', methods)) ?? '') as {
    error: { code: number }
  }
  assert.equal(parse.error.code, -32700)
  for (const bad of [
    [],
    'x',
    { jsonrpc: '1.0', id: 1, method: 'echo' },
    { jsonrpc: '2.0', id: 1 },
  ]) {
    assert.equal((await say(bad))?.id, null)
    assert.equal(((await say(bad))?.error as { code: number }).code, -32600)
  }
  const id = await say({ jsonrpc: '2.0', id: {}, method: 'echo' })
  assert.equal((id?.error as { code: number }).code, -32600)
})

// @obligation UE-36
void test('UE-36: the line splitter cuts lines, keeps a last line, and drops one over 1 MiB once', () => {
  const lines: string[] = []
  let long = 0
  const splitter = new LineSplitter(
    (line) => lines.push(line),
    () => (long += 1),
  )
  splitter.push('one\ntw')
  splitter.push('o\n\n  \nthree')
  splitter.end()
  assert.deepEqual(lines, ['one', 'two', 'three'])
  splitter.push('x'.repeat(maxLineBytes))
  splitter.push('y\nafter\n')
  splitter.push('z'.repeat(10))
  splitter.end()
  assert.equal(long, 1)
  assert.deepEqual(lines, ['one', 'two', 'three', 'after', 'zzzzzzzzzz'])
  splitter.push('é'.repeat(maxLineBytes / 2 + 1))
  assert.equal(long, 2)
  splitter.end()
  splitter.end()
})
