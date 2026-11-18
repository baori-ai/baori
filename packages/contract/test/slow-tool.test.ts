import { test } from 'node:test'
import assert from 'node:assert/strict'
import { checkManifest, checkPlan } from '../src/index.js'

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

const approvalPlan = (step: Record<string, unknown>) => ({
  plan: 1,
  agent: 'ask',
  version: '1.0.0',
  steps: [{ id: 'ask', kind: 'approval', approvers: ['lead'], via: { email: true }, ...step }],
})

void test('AC-7: an approval with a second reminder and one from before it are valid; one with no first is refused', () => {
  const both = { remindAfter: '1d', remindAgainAfter: '3d', within: '7d' }
  assert.equal(checkPlan(approvalPlan(both)).ok, true)
  assert.equal(checkPlan(approvalPlan({ remindAfter: '4h', within: '2d' })).ok, true)
  assert.equal(checkPlan(approvalPlan({})).ok, true)
  assert.equal(checkPlan(approvalPlan({ remindAgainAfter: '3d' })).ok, false)
  assert.equal(checkPlan(approvalPlan({ remindAfter: '1d', remindAgainAfter: 'soon' })).ok, false)
})

void test('AC-7: an agent.yaml approval entry may set remindAgainAfter as a duration', () => {
  const manifest = (again: string) => ({
    name: 'ask',
    version: '1.0.0',
    job: 'Ask the lead.',
    risk: 'low',
    approvals: { ask: { approvers: ['lead'], remindAgainAfter: again } },
  })
  assert.equal(checkManifest(manifest('2d')).ok, true)
  assert.equal(checkManifest(manifest('later')).ok, false)
})
