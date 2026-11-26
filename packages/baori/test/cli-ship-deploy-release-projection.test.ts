import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { projectionOf } from '../src/release/projection.js'
import { kitCases } from './release/release-support.js'

// @obligation AC-20
void test('AC-20: the projection of every kit case equals the projection the kit writes', () => {
  const cases = kitCases()
  assert.ok(cases.length >= 2)
  for (const one of cases) assert.deepEqual(projectionOf(one.plans), one.projection, one.name)
})

// @obligation AC-20
void test('AC-20: an agent with no money budget per run is refused with the fix', () => {
  const plan = { plan: 1, agent: 'loose', version: '1.0.0', steps: [] } as unknown as Plan
  assert.throws(
    () => projectionOf([plan]),
    (error: Error & { code?: string }) =>
      error.code === 'release-no-budget' && error.message.includes('Add budget: run: money'),
  )
})

// @obligation AC-20
void test('AC-20: the budget in minor units follows the currency: none for JPY, thousandths for KWD, hundredths for EUR', () => {
  const [kit] = kitCases()
  const [plan] = kit?.plans ?? []
  const priced = (amount: number, currency: string) => {
    const copy = JSON.parse(JSON.stringify(plan)) as { budget: { run: { money: object } } }
    copy.budget.run.money = { amount, currency }
    const [agent] = projectionOf([copy as unknown as Plan]).agents
    return (agent as unknown as { budget: { per_run: unknown } }).budget.per_run
  }
  assert.deepEqual(priced(500, 'JPY'), { amount_minor: 500, currency: 'JPY' })
  assert.deepEqual(priced(1.234, 'KWD'), { amount_minor: 1234, currency: 'KWD' })
  assert.deepEqual(priced(0.05, 'EUR'), { amount_minor: 5, currency: 'EUR' })
})
