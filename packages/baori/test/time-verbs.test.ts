import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Agent, type Flow } from '../src/index.js'
import type { Duration, FlowNode } from '../src/flow/nodes.js'
import { compile } from './__fixtures__/compile.js'
import { Lead } from './__fixtures__/shop/parts.js'
import { FindOrder } from './__fixtures__/shop/app/tools/FindOrder.js'

type Line = Flow<object, never>

class Holder extends Agent {}

function lastOf(
  build: (agent: Holder) => { record: () => { nodes: readonly FlowNode[] } },
): FlowNode {
  const nodes = build(new Holder()).record().nodes
  const last = nodes[nodes.length - 1]
  assert.ok(last !== undefined)
  return last
}

const expected: readonly (readonly [string, string, string])[] = [
  ['Minutes', '2m', '2 minutes'],
  ['Hours', '2h', '2 hours'],
  ['Days', '2d', '2 days'],
  ['Weeks', '2w', '2 weeks'],
  ['AMinute', '1m', 'a minute'],
  ['AnHour', '1h', 'an hour'],
  ['ADay', '1d', 'a day'],
  ['AWeek', '1w', 'a week'],
]

const families = ['within', 'remindAfter', 'escalateAfter'] as const

for (const family of families) {
  for (const [unit, code, words] of expected) {
    void test(`${family}${unit} on an approval line gives ${code}, said as ${words}`, () => {
      const node = lastOf((agent) => {
        const line = agent.step(FindOrder).approval(Lead)
        const call = Reflect.get(line, `${family}${unit}`) as (amount: number) => Line
        return call.call(line, 2)
      })
      assert.deepEqual(node[family], { code, words } satisfies Duration)
    })
  }
}

for (const [unit, code, words] of expected) {
  void test(`after${unit} on a step line gives ${code}, said as ${words}`, () => {
    const node = lastOf((agent) => {
      const line = agent.step(FindOrder)
      const call = Reflect.get(line, `after${unit}`) as (amount: number) => Line
      return call.call(line, 2)
    })
    assert.deepEqual(node.after, { code, words })
  })
}

void test('the generic forms take the amount and the unit', () => {
  const node = lastOf((agent) => agent.step(FindOrder).approval(Lead).within(3, 'days'))
  assert.deepEqual(node.within, { code: '3d', words: '3 days' })
  const after = lastOf((agent) => agent.step(FindOrder).after(5, 'minutes'))
  assert.deepEqual(after.after, { code: '5m', words: '5 minutes' })
})

void test('each wait verb compiles to its duration string and its sentence (AC-19)', async () => {
  const plan = await compile('flows/time.ts', 'Waits')
  const waits = plan.steps.flatMap((step) => (step.kind === 'wait' ? [step] : []))
  assert.deepEqual(
    waits.map((step) => [step.title, step.for ?? step.until]),
    [
      ['Wait 10 minutes', '10m'],
      ['Wait 2 hours', '2h'],
      ['Wait 3 days', '3d'],
      ['Wait 4 weeks', '4w'],
      ['Wait a minute', '1m'],
      ['Wait an hour', '1h'],
      ['Wait a day', '1d'],
      ['Wait a week', '1w'],
      ['Wait 5 minutes', '5m'],
      ['Wait for the new year', '2026-01-02T00:00:00.000Z'],
    ],
  )
})

void test('a wait without .as is wait; an untitled step takes its class name (AC-10)', async () => {
  const plan = await compile('flows/happy.ts', 'Happy')
  assert.equal(plan.steps.find((step) => step.kind === 'wait')?.id, 'wait')
  assert.equal(plan.steps.find((step) => step.id === 'tally')?.title, 'Tally')
})

void test('a wait until a moment without a title says so', () => {
  const node = lastOf((agent) => agent.step(FindOrder).waitUntil(new Date(Date.UTC(2027, 1, 3))))
  assert.deepEqual(node.pause, { until: '2027-02-03T00:00:00.000Z' })
})
