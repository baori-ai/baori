// @obligation AC-9
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { checkManifest, checkPlan } from '../src/index.js'

const plan = (approval: object): unknown => ({
  plan: 1,
  agent: 'demo',
  version: '1.0.0',
  steps: [{ id: 'ask', kind: 'approval', approvers: ['lead'], via: { email: true }, ...approval }],
})

const manifest = (approval: object): unknown => ({
  name: 'demo',
  version: '1.0.0',
  job: 'Plans meetings.',
  risk: 'low',
  approvals: { ask: { approvers: ['lead'], ...approval } },
})

const good = {
  canChange: ['meeting.start', 'meeting.end', 'meeting.title'],
  changeKinds: { 'meeting.start': 'start', 'meeting.end': 'end', 'meeting.title': 'text' },
}

void test('AC-9: a plan approval accepts dotted canChange names and changeKinds', () => {
  assert.equal(checkPlan(plan(good)).ok, true)
})

void test('AC-9: a plan approval without changeKinds stays valid', () => {
  assert.equal(checkPlan(plan({ canChange: ['amount'] })).ok, true)
})

void test('AC-9: a plan approval refuses a changeKinds value outside text, start, end', () => {
  assert.equal(checkPlan(plan({ changeKinds: { 'meeting.start': 'date' } })).ok, false)
})

void test('AC-9: a plan approval refuses changeKinds that is not an object', () => {
  assert.equal(checkPlan(plan({ changeKinds: ['start'] })).ok, false)
})

void test('AC-9: an agent approval accepts changeKinds', () => {
  assert.equal(checkManifest(manifest(good)).ok, true)
})

void test('AC-9: an agent approval refuses a changeKinds value outside the enum', () => {
  assert.equal(checkManifest(manifest({ changeKinds: { 'meeting.end': 'later' } })).ok, false)
})
