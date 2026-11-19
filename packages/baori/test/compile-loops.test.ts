import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compile, kindOf, refuses } from './__fixtures__/compile.js'

const loops = (name: string) => compile('flows/loops/loops.ts', name)

void test('AC-19: a flow with .each and .reduce lines builds an each and a reduce step with their inner steps and item key', async () => {
  const plan = await loops('both')
  const each = kindOf(plan, 'checked', 'each')
  const [inner] = each.steps
  assert.deepEqual(each, {
    id: 'checked',
    kind: 'each',
    title: 'For each of batch lines',
    reads: ['batch.lines'],
    itemKey: 'orderId',
    steps: [inner],
  })
  assert.deepEqual([inner.kind, inner.reads], ['tool', ['item.orderId']])
  const reduce = kindOf(plan, 'running', 'reduce')
  assert.equal(reduce.title, 'Go through batch lines, carrying something along')
  assert.deepEqual(reduce.start, { total: 0 })
  assert.equal(reduce.steps[0].id, 'sum')
  assert.equal(JSON.stringify(plan).includes('concurrency'), false)
})

void test('AC-20: a loop whose list is not a list stops the build with loop-list-not-list, a sentence and a fix', async () => {
  const message = await refuses(loops('notList'), 'loop-list-not-list')
  assert.match(
    message,
    /The each line checked .* cannot go through its list: batch\.count is not a list\./,
  )
  assert.match(message, /Name a list the context holds, such as \(c\) => c\.input\.lines\.$/)
  const computed = await refuses(loops('computed'), 'loop-list-not-list')
  assert.match(computed, /its list mapping does not name one list in the context/)
})

void test('AC-20: two loops with the same key, or a key a loop keeps, stop the build with loop-key-clash', async () => {
  const message = await refuses(loops('twoLoops'), 'loop-key-clash')
  assert.match(message, /has the key checked .*, which line 2 already uses\. Give it another key/)
  const kept = await refuses(loops('itemKey'), 'loop-key-clash')
  assert.match(
    kept,
    /has the key item .*, which the loop checked keeps for its item and its carried value\./,
  )
})
