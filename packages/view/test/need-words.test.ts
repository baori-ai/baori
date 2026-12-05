import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { agentWords, approvalQuestion, stepWords } from '../src/state/needs/need-words.js'

const plan = {
  plan: 1,
  agent: 'refund',
  version: '1',
  steps: [
    { id: 'issue', kind: 'code', title: 'Issue the refund, then log it' },
    { id: 'plain', kind: 'code' },
    { id: 'ask', kind: 'approval', approvers: ['finance'], binds: 'issue' },
    {
      id: 'when',
      kind: 'approval',
      approvers: ['finance'],
      condition: { label: 'when it is big' },
    },
    { id: 'lost', kind: 'approval', approvers: ['finance'], binds: 'gone' },
    { id: 'bare', kind: 'approval', approvers: ['finance'], binds: 'plain', title: 'Check it' },
  ],
} as unknown as Plan

void test('AC-5 FR-3: the step words name the number and the first clause of the title, or nothing', () => {
  assert.equal(stepWords(undefined, 'issue'), undefined)
  assert.equal(stepWords(plan, ''), undefined)
  assert.equal(stepWords(plan, 'gone'), undefined)
  assert.equal(stepWords(plan, 'issue'), 'step 1 of 6 · Issue the refund')
  assert.equal(stepWords(plan, 'plain'), 'step 2 of 6')
  assert.equal(stepWords(plan, 'bare'), 'step 6 of 6 · Check it')
})

void test('AC-5 FR-3: an approval asks what it lets happen, with its condition when it has one', () => {
  assert.equal(approvalQuestion(undefined, 'ask'), undefined)
  assert.equal(approvalQuestion(plan, 'issue'), undefined, 'not an approval')
  assert.equal(approvalQuestion(plan, 'gone'), undefined)
  assert.equal(approvalQuestion(plan, 'ask'), 'Issue the refund?')
  assert.equal(approvalQuestion(plan, 'when'), 'Let the agent go on, when it is big?')
  assert.equal(approvalQuestion(plan, 'lost'), 'Let the agent go on?')
  assert.equal(approvalQuestion(plan, 'bare'), 'Let the agent go on?')
})

void test('AC-5 FR-3: the asker is the agent by name, or nothing when the run names none', () => {
  assert.equal(agentWords('refund'), 'Refund agent')
  assert.equal(agentWords(''), '')
})
