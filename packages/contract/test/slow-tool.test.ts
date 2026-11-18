import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkPlan } from '../src/index.js'

const planWith = (step: Record<string, unknown>) => ({
  plan: 1,
  agent: 'verify',
  version: '1.0.0',
  steps: [{ id: 'check', kind: 'tool', tool: 'verify-identity', access: 'read', ...step }],
})

void test('AC-115: a slow tool step with its deadline is a valid plan', () => {
  assert.equal(checkPlan(planWith({ slow: true, deadline: '1h' })).ok, true)
  assert.equal(checkPlan(planWith({ slow: true, deadline: '30m', access: 'write' })).ok, true)
  assert.equal(checkPlan(planWith({})).ok, true)
})

void test('AC-115: the contract refuses a deadline without slow, a slow false and a slow without deadline', () => {
  assert.equal(checkPlan(planWith({ deadline: '1h' })).ok, false)
  assert.equal(checkPlan(planWith({ slow: false, deadline: '1h' })).ok, false)
  assert.equal(checkPlan(planWith({ slow: true })).ok, false)
  assert.equal(checkPlan(planWith({ slow: true, deadline: 'soon' })).ok, false)
})
