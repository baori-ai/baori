import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { test } from 'node:test'

import { customEventNames } from '@baori/contract'

import { customHandlers } from '../src/state/custom-events.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { approvalOf, stepOf, custom, made, stepRef } from './events-support.js'

const resolver = createRequire(import.meta.url)
const eventSchema = JSON.parse(
  readFileSync(resolver.resolve('@baori/contract/schema/events.json'), 'utf8'),
) as { $defs: Record<string, { properties?: { type?: { const?: string; enum?: string[] } } }> }

const typeNames = (): string[] =>
  Object.values(eventSchema.$defs).flatMap((definition) => {
    const type = definition.properties?.type
    return type?.const === undefined ? (type?.enum ?? []) : [type.const]
  })

const step = stepRef('s')

void test('AC-44: every custom event name of the contract has a reducer case', () => {
  assert.deepEqual(Object.keys(customHandlers).sort(), [...customEventNames].sort())
})

void test('AC-44: every event type of the schema reaches a case and marks nothing unknown', () => {
  const types = typeNames()
  assert.ok(types.length >= 12)
  for (const type of types) {
    const run = reduceAll([
      made(1, {
        type,
        name: 'data.flow',
        value: {},
        step,
        toolCallId: 'x',
        status: 'done',
        outcome: 'completed',
        message: 'x',
        snapshot: {},
      }),
    ])
    assert.deepEqual(run.unknown, [], type)
  }
})

void test('AC-4: an unknown event type shows a visible marker', () => {
  const run = reduceAll([made(1, { type: 'NEW_THING' })])
  assert.deepEqual(run.unknown, ['NEW_THING'])
  assert.equal(run.lastSeq, 1)
})

void test('AC-4: an unknown custom name shows a visible marker', () => {
  const run = reduceAll([custom(1, 'new.thing', {})])
  assert.deepEqual(run.unknown, ['new.thing'])
})

void test('AC-4: RUN_ERROR holds the first line of its sentence and no stack trace', () => {
  const run = reduceAll([
    made(1, { type: 'RUN_ERROR', message: 'The worker is gone.\n  at x (y.ts:1)' }),
  ])
  assert.equal(run.status, 'failed')
  assert.equal(run.sentence, 'The worker is gone.')
})

void test('AC-4: a failed step holds its stated sentence', () => {
  const run = reduceAll([
    made(1, {
      type: 'STEP_FINISHED',
      stepName: 's',
      step,
      status: 'failed',
      error: 'no order\nat z',
    }),
  ])
  assert.equal(stepOf(run, 's')?.status, 'failed')
  assert.equal(stepOf(run, 's')?.error, 'no order')
})

void test('AC-4: a parked run holds the reason, the operation and the unknown outcome', () => {
  const run = reduceAll([
    custom(1, 'write.sent', { step, operationId: 'op1', outcome: 'sent' }),
    custom(2, 'run.parked', {
      step,
      operationId: 'op1',
      reason: 'unknown-write',
      sentence: 'nobody knows\nat z',
    }),
    made(3, {
      type: 'STEP_FINISHED',
      stepName: 's',
      step,
      status: 'parked',
      error: 'a person must say',
    }),
  ])
  assert.equal(run.status, 'parked')
  assert.equal(run.sentence, 'nobody knows')
  assert.equal(stepOf(run, 's')?.status, 'parked')
  assert.equal(stepOf(run, 's')?.write?.outcome, 'unknown')
  assert.equal(stepOf(run, 's')?.write?.operationId, 'op1')
})

void test('AC-4: gate.stopped holds the reason, or where it hands over', () => {
  const reason = reduceAll([
    custom(1, 'gate.stopped', { step, action: { action: 'stop', reason: 'not a refund' } }),
  ])
  assert.equal(stepOf(reason, 's')?.sentence, 'not a refund')
  const handed = reduceAll([
    custom(1, 'gate.stopped', { step, action: { action: 'handOff', to: 'support' } }),
  ])
  assert.equal(stepOf(handed, 's')?.sentence, 'support')
  const bare = reduceAll([custom(1, 'gate.stopped', { step })])
  assert.equal(stepOf(bare, 's')?.sentence, '')
})

void test('AC-4: approval.expired holds the sentence and closes the approval', () => {
  const run = reduceAll([
    custom(1, 'approval.requested', { approvalId: 'a', step, approvers: ['lead'], count: 1 }),
    custom(2, 'approval.expired', { approvalId: 'a', reason: 'no approval within 2 days' }),
  ])
  assert.equal(approvalOf(run, 's')?.status, 'expired')
  assert.equal(approvalOf(run, 's')?.sentence, 'no approval within 2 days')
})

void test('FR-39: a request with few fields fills in plain defaults', () => {
  const run = reduceAll([custom(1, 'approval.requested', { step })])
  const approval = approvalOf(run, 's')
  assert.equal(approval?.count, 1)
  assert.deepEqual(approval.approvers, [])
  assert.equal(approval.expiresAt, undefined)
  assert.equal(approval.id, undefined)
})

void test('FR-43: an answer with no change keeps the proposed values, and a decline says so', () => {
  const run = reduceAll([
    custom(1, 'approval.requested', { approvalId: 'a', step, proposed: { amount: 5 } }),
    custom(2, 'approval.answered', { approvalId: 'a', decision: 'declined' }),
  ])
  assert.equal(approvalOf(run, 's')?.status, 'declined')
  assert.equal(approvalOf(run, 's')?.approved?.amount, 5)
  assert.equal(approvalOf(run, 's')?.by, undefined)
})

void test('FR-27: reminders, binding and refusal are kept against the approval', () => {
  const run = reduceAll([
    custom(1, 'approval.requested', { approvalId: 'a', step }),
    custom(2, 'approval.reminded', { approvalId: 'a' }),
    custom(3, 'approval.escalated', { approvalId: 'a' }),
    custom(4, 'approval.bound', { step, operationId: 'o' }),
    custom(5, 'approval.refused', { step, reason: 'over its line' }),
  ])
  assert.deepEqual(approvalOf(run, 's')?.notes, ['reminded', 'escalated'])
  assert.equal(approvalOf(run, 's')?.bound, true)
  assert.equal(approvalOf(run, 's')?.status, 'refused')
  assert.equal(approvalOf(run, 's')?.sentence, 'over its line')
})

void test('FR-27: a refused channel answer is noted with its channel and reason, or plain words', () => {
  const run = reduceAll([
    custom(1, 'approval.requested', { approvalId: 'a', step }),
    custom(2, 'approval.answer_refused', {
      approvalId: 'a',
      via: 'slack',
      reason: 'not an approver',
    }),
    custom(3, 'approval.answer_refused', { approvalId: 'a' }),
  ])
  assert.deepEqual(approvalOf(run, 's')?.notes, [
    'a slack answer was refused: not an approver',
    'a channel answer was refused: ',
  ])
})

void test('FR-27: an event about no known step changes nothing but its seq', () => {
  const names = [
    'approval.answered',
    'approval.expired',
    'approval.bound',
    'approval.reminded',
    'approval.requested',
    'gate.stopped',
  ]
  names.forEach((name, at) => {
    const run = reduceAll([custom(at + 1, name, { approvalId: 'nope' })])
    assert.deepEqual(run.steps, {}, name)
    assert.deepEqual(run.approvals, {}, name)
  })
})

void test('FR-32: a fallback, a guard stop, a budget stop, a wait and a notice are read', () => {
  const run = reduceAll([
    custom(1, 'fallback.used', { step, fallback: stepRef('s.alt'), error: 'first failed\nat z' }),
    custom(2, 'guard.blocked', { step, reason: 'no permission' }),
    custom(3, 'budget.stopped', { reason: 'over budget' }),
    custom(4, 'wait.started', { step }),
    custom(5, 'notify.sent', { step }),
    custom(6, 'write.reconciled', { step }),
    custom(7, 'agent.finished', { step }),
    custom(8, 'data.flow', { to: step, reads: [] }),
  ])
  assert.deepEqual(stepOf(run, 's')?.fallback, { path: 's.alt', error: 'first failed' })
  assert.equal(stepOf(run, 's')?.sentence, 'no permission')
  assert.equal(run.sentence, 'over budget')
  assert.equal(stepOf(run, 's')?.wait?.ended, false)
  assert.deepEqual(stepOf(run, 's')?.notify, {})
  assert.deepEqual(stepOf(run, 's')?.write, {})
  assert.deepEqual(stepOf(run, 's')?.dataClasses, [])
})

void test('FR-32: a fallback naming no fallback step and with no error is read as far as it goes', () => {
  const none = reduceAll([custom(1, 'fallback.used', { step })])
  assert.equal(stepOf(none, 's')?.fallback, undefined)
  const bare = reduceAll([custom(1, 'fallback.used', { step, fallback: stepRef('alt') })])
  assert.deepEqual(stepOf(bare, 's')?.fallback, { path: 'alt' })
})

void test('FR-27: a step reference with only a path, and values of the wrong shape, read safely', () => {
  const run = reduceAll([
    custom(1, 'approval.requested', { step: { path: 'p', title: 't' }, approvers: 'x', shows: 3 }),
    custom(2, 'wait.ended', { step: { path: 'p' } }),
    custom(3, 'agent.started', { step: 'nope' }),
  ])
  assert.deepEqual(approvalOf(run, 'p')?.approvers, [])
  assert.deepEqual(approvalOf(run, 'p')?.shows, {})
  assert.equal(stepOf(run, 'p')?.kind, 'unknown')
  assert.equal(stepOf(run, 'p')?.id, 'p')
})

void test('AC-69: a park for a version that is gone is no unknown write and no budget wait', () => {
  const run = reduceAll([
    custom(1, 'run.parked', {
      step,
      reason: 'version-unavailable',
      sentence: 'version 3 of this agent is no longer here',
    }),
  ])
  assert.equal(run.status, 'parked')
  assert.equal(run.sentence, 'version 3 of this agent is no longer here')
  assert.equal(run.budget, undefined)
  assert.notEqual(stepOf(run, 's')?.status, 'unknown')
})
