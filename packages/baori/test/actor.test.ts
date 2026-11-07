import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan, Step } from '@baori/contract'

import { compile, refuses } from './__fixtures__/compile.js'

const stepOf = (plan: Plan, id: string): Step | undefined =>
  plan.steps.find((step) => step.id === id)

void test('AC-7: a mapping and a condition may read c.actor, and the plan records the read', async () => {
  const plan = await compile('flows/wiring.ts', 'ByActor')
  assert.deepEqual(stepOf(plan, 'order')?.reads, ['actor.kind', 'input.orderId'])
  const person = stepOf(plan, 'person')
  assert.ok(person !== undefined && 'condition' in person)
  assert.deepEqual(person.condition.reads, ['actor.kind'])
})

void test('AC-7: a step keyed actor stops the build', async () => {
  const message = await refuses(compile('flows/rules.ts', 'actorKey'), 'reserved-key')
  assert.match(message, /keeps for who started the run/)
})
