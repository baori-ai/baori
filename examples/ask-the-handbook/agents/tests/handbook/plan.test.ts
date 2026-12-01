import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkPlan, explain } from '@baori/contract'
import { compileAgent } from 'baori'

import { documentOf } from '../../app/handbook/steps/citation.js'
import { contact, TellAsker } from '../../app/handbook/steps/TellAsker.js'

const root = fileURLToPath(new URL('../..', import.meta.url))
const plan = await compileAgent({ root, agent: 'ask-the-handbook' })

void test('the agent compiles, passes checkPlan and is granted only the handbook', () => {
  const checked = checkPlan(plan)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(plan.knowledge, ['handbook:read'])
})

void test('the plan searches, notifies, tells the asker and hands over before any answer, with no approval', () => {
  assert.deepEqual(
    plan.steps.map((step) => `${step.kind}:${step.id}`),
    [
      'knowledge:handbook',
      'notify:nothingCovers',
      'code:told',
      'gate:unlessHandbookLength',
      'ai:answer',
    ],
  )
})

void test('the gate hands the question to the people team', () => {
  const gate = plan.steps.find((step) => step.kind === 'gate') as unknown as {
    otherwise: { action: string; to: string }
  }
  assert.deepEqual(gate.otherwise, { action: 'handover', to: 'people-team' })
})

void test('the asker is told the question went to the named contact', () => {
  const told = new TellAsker().run().told
  assert.ok(told.includes(contact))
  assert.match(told, /went to/u)
})

void test('the source is the title of the document, the first part of the passage address', () => {
  assert.equal(documentOf([{ address: 'Leave policy > Annual leave' }]), 'Leave policy')
  assert.equal(documentOf([]), '')
})
