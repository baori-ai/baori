import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { explainSteps } from '../src/explain.js'
import type { Plan, Step } from '../src/types.js'

const plan = JSON.parse(
  readFileSync(new URL('../examples/refund/plan.json', import.meta.url), 'utf8'),
) as Plan

void test('FR-50: the sentences of a plan come in flow order with their depth, from its titles', () => {
  const steps = explainSteps(plan)
  assert.deepEqual(
    steps.map(({ path }) => path),
    [
      'customerNotes',
      'policies',
      'type',
      'unlessType',
      'lookups',
      'lookups.order',
      'lookups.customer',
      'fraud',
      'fraud.history',
      'fraud.verdict',
      'unlessFraudOk',
      'largeRefund',
      'fourEyes',
      'wait',
      'refund',
      'reply',
      'rememberCustomerNotes',
      'secondContact',
      'refundIssued',
    ],
  )
  assert.equal(steps[2]?.title, 'Classify the ticket')
  assert.equal(steps[2].depth, 0)
  assert.equal(steps[5]?.depth, 1)
})

void test('FR-50: a step with no title has none, and no sentence is composed', () => {
  const steps = explainSteps({ steps: [{ id: 'x', kind: 'code', step: 'x' } as unknown as Step] })
  assert.deepEqual(steps, [{ path: 'x', depth: 0 }])
})

void test('FR-50: the function imports no validator', () => {
  const source = readFileSync(new URL('../src/explain.ts', import.meta.url), 'utf8')
  assert.doesNotMatch(source, /ajv|from '\.\/index/)
})
