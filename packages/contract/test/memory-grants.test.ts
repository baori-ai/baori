import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { parse as parseYaml } from 'yaml'
import { checkManifest, checkPlan } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const refund = (name: string): string =>
  readFileSync(join(here, '..', 'examples', 'refund', name), 'utf8')
const manifest = (): Record<string, unknown> =>
  parseYaml(refund('agent.yaml')) as Record<string, unknown>
const plan = (): Record<string, unknown> =>
  JSON.parse(refund('plan.json')) as Record<string, unknown>

void test('FR-1: agent.yaml grants memory as name:read and name:write, with a package prefix allowed', () => {
  const memory = ['customer-notes:read', 'customer-notes:write', 'jira/customer-notes:read']
  assert.equal(checkManifest({ ...manifest(), memory }).ok, true)
  assert.equal(checkManifest({ ...manifest(), memory: [] }).ok, true)
})

void test('FR-1: agent.yaml grants knowledge as name:read only, so no agent can write knowledge', () => {
  assert.equal(checkManifest({ ...manifest(), knowledge: ['policies:read'] }).ok, true)
  assert.equal(checkManifest({ ...manifest(), knowledge: ['acme/policies:read'] }).ok, true)
  assert.equal(checkManifest({ ...manifest(), knowledge: ['policies:write'] }).ok, false)
  assert.equal(checkManifest({ ...manifest(), knowledge: [{}] }).ok, false)
})

void test('FR-1: a grant with a bad name, a second prefix, no access or another access is refused', () => {
  for (const memory of [
    ['CustomerNotes:read'],
    ['a/b/c:read'],
    ['customer-notes'],
    ['customer-notes:admin'],
    ['/customer-notes:read'],
    ['customer-notes:read', 'customer-notes:read'],
  ]) {
    assert.equal(checkManifest({ ...manifest(), memory }).ok, false, memory.join(','))
  }
  assert.equal(checkManifest({ ...manifest(), memory: {} }).ok, false)
})

void test('FR-1: the plan carries the memory and knowledge grants the compiler copies from agent.yaml', () => {
  const granted = { memory: ['customer-notes:write'], knowledge: ['policies:read'] }
  assert.equal(checkPlan({ ...plan(), ...granted }).ok, true)
  assert.equal(checkPlan({ ...plan(), knowledge: ['policies:write'] }).ok, false)
  assert.equal(checkPlan({ ...plan(), memory: ['customer-notes:delete'] }).ok, false)
})

const withPolicies = (extra: Record<string, unknown>): Record<string, unknown> => {
  const whole = plan()
  const steps = (whole.steps as Record<string, unknown>[]).map((step) =>
    step.kind === 'knowledge' ? { ...step, ...extra } : step,
  )
  return { ...whole, steps }
}

void test('AC-38: a knowledge step names the model list that shapes it, beside the modelShaping switch', () => {
  assert.equal(checkPlan(withPolicies({ modelShaping: true, shapingModels: 'fast' })).ok, true)
  assert.equal(checkPlan(withPolicies({ modelShaping: true, shapingModels: '' })).ok, false)
  assert.equal(checkPlan(withPolicies({ shapingModels: 3 })).ok, false)
})

void test('AC-22: a personal set declares its embedding override on the step, off unless said', () => {
  assert.equal(checkPlan(withPolicies({ personalEmbedding: true })).ok, true)
  assert.equal(checkPlan(withPolicies({ personalEmbedding: 'yes' })).ok, false)
})
