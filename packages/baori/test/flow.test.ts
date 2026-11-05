import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Agent, BuildError, HandOver, step, type Flow } from '../src/index.js'
import { OnFailed } from '../src/flow/OnFailed.js'
import type { Otherwise } from '../src/flow/nodes.js'
import { FindOrder } from './__fixtures__/shop/app/tools/FindOrder.js'

const failing = new OnFailed((action: Otherwise) => action)

void test('an alert to a #channel goes to Slack', () => {
  assert.deepEqual(failing.alert('#ops'), { action: 'alert', via: { slack: '#ops' } })
})

void test('handing over and stopping name the team and the reason', () => {
  assert.deepEqual(failing.handOver('finance'), { action: 'handover', to: 'finance' })
  assert.deepEqual(failing.stop('done'), { action: 'stop', reason: 'done' })
  assert.deepEqual(HandOver.to('legal'), { action: 'handover', to: 'legal' })
})

void test('a modifier before any line is refused with a sentence', () => {
  const empty = new Agent().flow() as unknown as Flow<object, never>
  assert.throws(
    () => empty.title('x'),
    (error: unknown) => {
      assert.ok(error instanceof BuildError)
      assert.match(
        error.message,
        /^\.title\(\) on line 1 applies to .* but the flow has no line before it/,
      )
      return true
    },
  )
})

void test('a parallel entry records its modifiers as data', () => {
  const entry = step(FindOrder)
    .optional()
    .title('Find it')
    .with(() => ({ orderId: 'x' }))
  const node = entry.toNode(2)
  assert.equal(node.line, 2)
  assert.equal(node.optional, true)
  assert.equal(node.title, 'Find it')
  assert.equal(typeof node.map, 'function')
})
