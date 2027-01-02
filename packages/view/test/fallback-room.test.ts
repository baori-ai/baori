import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { fallbackRoom } from '../src/diagram/journey/fallback-room.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { refundPlan } from './events-support.js'
import { withFallback } from './story/fallback-text-support.js'

const step = (title: string, fallback?: string): Step =>
  ({
    id: 'pay',
    kind: 'tool',
    title,
    ...(fallback === undefined ? {} : { orUse: { id: 'other', kind: 'tool', title: fallback } }),
  }) as unknown as Step

const heightOf = (graph: ReturnType<typeof planGraph>, id: string): number =>
  graph.nodes.find((node) => node.id === id)?.height ?? 0

void test('AC-127: a story draws a step higher by the lines of its Fallback text and its title, in parts of 8', () => {
  assert.equal(
    fallbackRoom(step('A step with a title of many, many words that has no fallback')),
    0,
  )
  assert.equal(fallbackRoom(step('Pay', 'Ask')), 0, 'one line of each fits in the usual box')
  const short = fallbackRoom(step('Issue the refund, once', 'Queue a manual refund'))
  const long = fallbackRoom(step('Issue the refund, once', 'Ask a colleague to pay it by hand'))
  assert.ok(long > short)
  assert.equal(long % 8, 0)
})

void test('AC-127: past six lines the box grows no further, and a word longer than a line counts as the lines it takes', () => {
  const words = (many: number): string => Array.from({ length: many }, () => 'word').join(' ')
  assert.equal(fallbackRoom(step('Pay', words(60))), fallbackRoom(step('Pay', words(40))))
  const one = fallbackRoom(step('Pay', 'x'.repeat(18)))
  assert.ok(fallbackRoom(step('Pay', 'x'.repeat(70))) > one)
  assert.ok(fallbackRoom(step('x'.repeat(70), 'Ask')) > 0)
})

void test('AC-127: only the story asks for the room, so the other drawings keep the size of every box', () => {
  const plan = withFallback('Ask a colleague of the finance team to pay this refund by hand')
  const usual = planGraph(plan)
  const story = planGraph(plan, new Set(), fallbackRoom)
  assert.equal(heightOf(usual, 'refund'), heightOf(planGraph(refundPlan()), 'refund'))
  assert.ok(heightOf(story, 'refund') > heightOf(usual, 'refund'))
  assert.equal(heightOf(story, 'classify'), heightOf(usual, 'classify'))
})
