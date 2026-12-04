import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { numberedSteps } from '../src/state/parts/plan-parts.js'
import { policyRules, stepRules } from '../src/state/policies/policy-rules.js'
import { refundPlan } from './events-support.js'

const bare = (fields: object = {}): Plan =>
  ({
    plan: 1,
    agent: 'notes',
    version: '1',
    steps: [{ id: 'a', kind: 'code' }],
    ...fields,
  }) as unknown as Plan

void test('AC-40: a plan with no budget and no approvals leaves those groups out and fills nothing', () => {
  const policy = policyRules(bare())
  assert.deepEqual(policy.groups, [])
  assert.deepEqual(policy.summary, [])
  assert.equal(policy.job, undefined)
  assert.equal(policy.name, 'notes')
  assert.equal(policy.about, 'notes agent')
  assert.deepEqual(policy.stepRules, [])
})

void test('AC-40: the refund plan gives its job, three lines and the groups it carries', () => {
  const policy = policyRules(refundPlan())
  assert.equal(policy.about, 'Refund agent · medium risk · owned by support')
  assert.equal(policy.summary.length, 3)
  assert.match(policy.job ?? '', /^Decide whether a ticket/)
  assert.deepEqual(
    policy.groups.map(({ id }) => id),
    ['never', 'asks', 'spend', 'use', 'data'],
  )
  const asks = policy.groups.find(({ id }) => id === 'asks')?.lines
  assert.deepEqual(asks, [
    'support-lead approve when order total is over 100, within 2d, reminded after 4h, then support-manager after 1d',
    'support-lead, finance approve when order total is over 1000, within 2d',
  ])
  assert.deepEqual(policy.groups.find(({ id }) => id === 'spend')?.lines, [
    'Up to 0.05 EUR, 20 steps, 2d a run',
    'Up to 200 EUR a month',
  ])
})

void test('AC-40: spend, use and data say only what the plan holds', () => {
  const plan = bare({
    title: 'Notes',
    risk: 'low',
    manifest: { job: 'Keeps notes.', owner: { person: 'ana' } },
    captureContent: false,
    runFolderDays: 7,
    budget: {
      month: { tokens: 900 },
      park: { most: { money: { amount: 2, currency: 'EUR' } }, wait: '1d' },
    },
    steps: [
      { id: 'k', kind: 'knowledge', set: 'faq', verb: 'search', forReads: [], dataClass: 'public' },
      { id: 'k2', kind: 'knowledge', set: 'faq', verb: 'search', forReads: [] },
      { id: 'm', kind: 'memory', memory: 'notes', verb: 'remember', keepDays: 30 },
      { id: 'm2', kind: 'memory', memory: 'notes', verb: 'recall' },
      {
        id: 't',
        kind: 'tool',
        tool: 'post',
        access: 'write',
        service: 'slack',
        connection: 'slack',
        hosts: ['slack.com'],
      },
      {
        id: 't2',
        kind: 'tool',
        tool: 'post',
        access: 'write',
        service: 'slack',
        connection: 'slack',
        hosts: ['slack.com'],
      },
      {
        id: 'ok',
        kind: 'approval',
        approvers: ['lead'],
        via: {},
        remindAfter: '1d',
        escalateTo: ['head'],
        escalateAfter: '2d',
      },
      { id: 'ok2', kind: 'approval', approvers: ['lead'], via: {}, escalateTo: ['head'] },
    ],
  })
  const policy = policyRules(plan)
  assert.equal(policy.about, 'Notes agent · low risk · owned by ana')
  const lines = Object.fromEntries(policy.groups.map(({ id, lines }) => [id, lines]))
  assert.deepEqual(lines, {
    asks: ['lead approve, reminded after 1d, then head after 2d', 'lead approve, then head'],
    spend: [
      'Up to 900 tokens a month',
      'At its limit it waits up to 1d for a person, who may raise it to 2 EUR',
    ],
    use: ['slack: post writes through slack, reaching slack.com'],
    data: [
      'Run content stays out of traces',
      'Run files are kept 7 days after a run ends',
      'Searches faq, public data',
      'Keeps notes for 30 days after its last write',
    ],
  })
  const reads = policyRules(
    bare({ captureContent: true, steps: [{ id: 'r', kind: 'tool', tool: 'get', access: 'read' }] }),
  )
  assert.deepEqual(
    reads.groups.map(({ lines }) => lines),
    [['get: get reads'], ['Run content may leave in traces']],
  )
})

void test('AC-45 AC-50: rules on single steps carry the shared step numbers', () => {
  const plan = refundPlan()
  const numbers = new Map(numberedSteps(plan.steps).map(({ path, number }) => [path, number]))
  const rules = stepRules(plan)
  assert.ok(rules.length > 0)
  const wait = rules.find(({ words }) => words === 'Waits 10m')
  assert.equal(wait?.number, numbers.get('wait'))
  assert.equal(wait?.title, 'Wait 10 minutes')
  const untitled = stepRules(bare({ steps: [{ id: 'w', kind: 'wait', for: '1m' }] }))
  assert.deepEqual(untitled, [{ number: 1, title: 'w', words: 'Waits 1m' }])
})
