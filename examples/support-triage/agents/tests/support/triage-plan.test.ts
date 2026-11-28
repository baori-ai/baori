import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkPlan, explain } from '@baori/contract'
import { compileShop } from './fixtures/project.js'

const samples = JSON.parse(
  readFileSync(new URL('../../app/support/agents/triage/samples.json', import.meta.url), 'utf8'),
) as readonly { readonly customerId: string; readonly body: string }[]

void test('AC-14: the triage agent compiles, passes checkPlan and is granted only what it uses', async () => {
  const plan = await compileShop('triage')
  const checked = checkPlan(plan)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(plan.memory, ['customer-notes:read', 'customer-notes:write'])
  assert.deepEqual(plan.knowledge, ['policies:read'])
  assert.deepEqual(
    plan.steps.map((step) => `${step.kind}:${step.id}`),
    [
      'memory:customerNotes',
      'knowledge:policies',
      'tool:order',
      'notify:secondContact',
      'gate:unlessPoliciesLength',
      'ai:reply',
      'memory:rememberCustomerNotes',
    ],
  )
})

void test('AC-12, AC-13: the samples hold Sara twice, another customer, worn shoes and Belgium', () => {
  const sara = samples.filter((sample) => sample.customerId === 'C-21')
  assert.equal(sara.length, 2)
  assert.ok(samples.some((sample) => sample.body.includes('wore once')))
  assert.ok(samples.some((sample) => sample.body.includes('Belgium')))
  assert.ok(new Set(samples.map((sample) => sample.customerId)).size >= 3)
})
