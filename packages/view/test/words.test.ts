import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import {
  conditionOf,
  kindWord,
  kindWords,
  peopleOf,
  statusWord,
  titleOf,
  toneOf,
  UNKNOWN_KIND,
} from '../src/diagram/words.js'
import { stepStatuses } from '../src/state/run-state.js'
import { refundPlan } from './events-support.js'

const resolver = createRequire(import.meta.url)
const planSchema = readFileSync(resolver.resolve('@baori/contract/schema/plan.json'), 'utf8')

const schemaKinds = (): string[] =>
  [...planSchema.matchAll(/"kind":\s*\{\s*"const":\s*"(\w+)"/g)].map(([, kind = '']) => kind)

void test('AC-44: every plan kind of the schema has a word, and a new one fails', () => {
  const kinds = schemaKinds()
  assert.ok(kinds.length >= 12)
  assert.deepEqual(Object.keys(kindWords).sort(), [...new Set(kinds)].sort())
})

void test('RL-5931: an unknown kind reads as unknown', () => {
  assert.equal(kindWord('novel'), UNKNOWN_KIND)
  assert.equal(kindWord('gate'), 'gate')
})

void test('FR-31: every status has a word and a tone', () => {
  for (const status of [...stepStatuses, 'idle'] as const) {
    assert.ok(statusWord(status).length > 0)
    assert.ok(toneOf(status).length > 0)
  }
  assert.equal(statusWord('unknown'), 'outcome unknown, reconciling')
  assert.equal(toneOf('failed'), 'attention')
  assert.equal(toneOf('parked'), 'attention')
})

void test('FR-30: an approval shows its condition label from the plan verbatim', () => {
  const step = refundPlan().steps.find(({ id }) => id === 'largeRefund')
  assert.ok(step !== undefined)
  assert.equal(conditionOf(step), 'when order total is over 100')
  assert.equal(titleOf(step), 'When order total is over 100, support lead approves within 2 days')
  assert.equal(conditionOf({ id: 'x', kind: 'code', step: 'x' } as unknown as Step), undefined)
  assert.equal(titleOf({ id: 'x', kind: 'code', step: 'x' } as unknown as Step), 'x')
})

void test('FR-39: an approval says who answers and within how long, from the plan', () => {
  const step = refundPlan().steps.find(({ id }) => id === 'largeRefund')
  assert.ok(step !== undefined)
  assert.equal(peopleOf(step), 'support-lead, within 2d')
  assert.equal(peopleOf({ id: 'x', kind: 'approval', approvers: ['a'] } as unknown as Step), 'a')
  assert.equal(peopleOf({ id: 'x', kind: 'code' } as unknown as Step), '')
})
