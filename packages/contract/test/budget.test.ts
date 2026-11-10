import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkEvent, checkPlan, explain } from '../src/index.js'

const raised = (value: Record<string, unknown>): Record<string, unknown> => ({
  type: 'CUSTOM',
  timestamp: 1793714400000,
  runId: 'run_1',
  seq: 7,
  name: 'budget.raised',
  by: 'sara',
  value,
})

const raise = {
  step: { id: 'type', path: 'type', kind: 'ai' },
  by: 'sara',
  envelope: 'run',
  field: 'money',
  old: 2,
  new: 5,
}

const planWith = (budget: Record<string, unknown>): Record<string, unknown> => ({
  plan: 1,
  agent: 'demo',
  version: '1.0.0',
  budget,
  steps: [{ id: 'a', kind: 'code' }],
})

void test('AC-23: budget.raised names who raised which limit from what to what, and nothing else', () => {
  const ok = checkEvent(raised(raise))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  assert.equal(checkEvent(raised({ ...raise, approvalId: 'ap_1' })).ok, false)
  assert.equal(checkEvent(raised({ ...raise, envelope: 'step' })).ok, false)
  const nameless: Record<string, unknown> = { ...raise }
  delete nameless.by
  assert.equal(checkEvent(raised(nameless)).ok, false)
})

void test('AC-18: a plan budget may opt in to parking with its most and its wait', () => {
  const run = { money: { amount: 2, currency: 'EUR' } }
  const park = { most: { money: { amount: 10, currency: 'EUR' } }, wait: '1h' }
  const ok = checkPlan(planWith({ run, park }))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  assert.ok(checkPlan(planWith({ run })).ok)
  assert.equal(checkPlan(planWith({ run, park: { most: park.most } })).ok, false)
  assert.equal(checkPlan(planWith({ run, park: { ...park, ask: true } })).ok, false)
})
