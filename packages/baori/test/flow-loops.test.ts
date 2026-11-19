import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Agent, BuildError, step, type Flow, type LoopCtx } from '../src/index.js'
import { FindOrder } from './__fixtures__/shop/app/tools/FindOrder.js'

interface Line {
  readonly id: string
  readonly qty: number
}
interface Ctx {
  readonly input: { readonly lines: readonly Line[] }
}

const start = (): Flow<Ctx, never> => new Agent().flow() as unknown as Flow<Ctx, never>

void test('AC-19: an each line records its list, its inner entries and its item key', () => {
  const flow = start()
    .each(
      'checked',
      (c) => c.input.lines,
      () => [step(FindOrder).with((c: LoopCtx<Line>) => ({ orderId: c.item.id }))],
    )
    .keyedBy('id')
  const [node] = flow.record().nodes
  assert.equal(node?.kind, 'each')
  assert.equal(node.id, 'checked')
  assert.equal(node.itemKey, 'id')
  assert.equal(typeof node.list, 'function')
  assert.deepEqual(
    node.entries?.map((entry) => [entry.line, entry.target]),
    [[1, FindOrder]],
  )
})

void test('AC-19: a reduce line records its start and its inner entries, and types its key as the carried value', () => {
  const flow = start().reduce(
    'total',
    (c) => c.input.lines,
    0,
    () => [step(FindOrder)],
  )
  const [node] = flow.record().nodes
  assert.equal(node?.kind, 'reduce')
  assert.equal(node.start, 0)
  assert.equal(node.entries?.length, 1)
  const typed: Flow<Ctx & { readonly total: number }, 'total'> = flow
  assert.equal(typed, flow)
})

void test('AC-19: an each key is typed as a list of every item entries', () => {
  const flow = start().each(
    'found',
    (c) => c.input.lines,
    () => [step(FindOrder)],
  )
  const typed: Flow<
    Ctx & { readonly found: readonly { readonly order: { id: string; total: number } }[] },
    'found'
  > = flow
  assert.equal(typed, flow)
})

void test('AC-20: a reduce takes no item key: .keyedBy on it is refused with a sentence', () => {
  const flow = start().reduce(
    'total',
    (c) => c.input.lines,
    0,
    () => [step(FindOrder)],
  )
  assert.throws(
    () => flow.keyedBy('id'),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'misplaced-modifier' &&
      error.message.includes('applies to each lines, but line 1 is a reduce line'),
  )
})

void test('AC-20: reading the item or the carried value while the flow is built stops it with a fix', () => {
  for (const read of [
    (item: Line) => item.id,
    (_item: Line, carried: number) => carried.toFixed(),
  ]) {
    assert.throws(
      () =>
        start().reduce(
          'total',
          (c) => c.input.lines,
          0,
          (item, carried) => {
            read(item, carried)
            return [step(FindOrder)]
          },
        ),
      (error: unknown) =>
        error instanceof BuildError &&
        error.code === 'loop-value-at-build' &&
        /The reduce line total reads the (item|carried) while the flow is built/.test(
          error.message,
        ) &&
        error.message.includes('.with((c) => c.'),
    )
  }
})
