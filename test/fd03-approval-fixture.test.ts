// @obligation AC-17
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  checkApprovers,
  checkPlan,
  explain,
  walkPlan,
  type Plan,
  type Step,
} from '../packages/contract/src/index.js'

type ApprovalStep = Extract<Step, { kind: 'approval' }>

const fixtures = join(
  dirname(fileURLToPath(import.meta.url)),
  '..',
  'docker',
  'runtime',
  'approval-fixtures',
)
const read = (...parts: string[]): unknown =>
  JSON.parse(readFileSync(join(fixtures, ...parts), 'utf8'))

void test('AC-17: the FD03 refund plan passes checkPlan with an amount-bearing high-risk approval step', () => {
  const checked = checkPlan(read('plans', 'refund-approval.json'))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  const plan: Plan = checked.value
  assert.equal(plan.risk, 'high')
  const approvals: ApprovalStep[] = []
  walkPlan(plan, (step) => {
    if (step.kind === 'approval') approvals.push(step)
  })
  const large = approvals.find((step) => step.id === 'largeRefund')
  assert.ok(large, 'the plan has the over-100 approval step')
  assert.ok(large.shows?.includes('input.amount') === true, 'the approval shows the amount')
  assert.deepEqual(
    large.canChange,
    ['amount'],
    'the approver may answer approve with another amount',
  )
  assert.deepEqual(approvals.find((step) => step.id === 'fourEyes')?.approvers, [
    'support-lead',
    'finance',
  ])
})

void test('AC-17: the FD03 approvers file validates and names Egret subjects', () => {
  const checked = checkApprovers(read('approvers.json'))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  const people = Object.values(checked.value.people)
  assert.ok(people.length >= 3, 'two different people can answer, and a third is not the starter')
  for (const person of people) {
    const subject = person.users?.egret ?? ''
    assert.notEqual(subject, '', 'each person has a subject at the egret issuer')
    assert.ok(!subject.includes('@'), 'a subject is never an email')
  }
  assert.ok(
    people.some((p) => p.roles.includes('finance')) &&
      people.some((p) => p.roles.includes('support-lead')),
  )
})
