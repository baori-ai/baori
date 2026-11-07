import assert from 'node:assert/strict'
import { test } from 'node:test'

import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun, type ApprovalState } from '../src/state/run-state.js'
import {
  activePath,
  announcement,
  holdPath,
  clockText,
  deadlineOf,
  deadlineText,
  durationText,
  moneyText,
  pendingApproval,
  runClockMs,
  stepCount,
  stoppedSentence,
  valueText,
} from '../src/state/selectors.js'
import { approvalOf, custom, made, refundEvents, stepRef } from './events-support.js'

const approval = (expiresAt?: number): ApprovalState => ({
  path: 'a',
  status: 'pending',
  approvers: [],
  count: 1,
  shows: {},
  proposed: {},
  canChange: [],
  bound: false,
  notes: [],
  ...(expiresAt === undefined ? {} : { expiresAt }),
})

void test('AC-6: the card reads open one tick before the deadline and past it exactly at it', () => {
  assert.deepEqual(deadlineOf(approval(5000), 4999), { open: true, leftMs: 1 })
  assert.deepEqual(deadlineOf(approval(5000), 5000), { open: false, leftMs: 0 })
  assert.deepEqual(deadlineOf(approval(5000), 6000), { open: false, leftMs: 0 })
})

void test('AC-6: an approval with no deadline has none to read', () => {
  assert.equal(deadlineOf(approval(), 1), undefined)
})

void test('FR-39: the deadline reads in days, hours or a clock', () => {
  assert.equal(deadlineText(2 * 86_400_000 + 3_600_000), '2d 1h left')
  assert.equal(deadlineText(3_660_000), '1h 1m left')
  assert.equal(deadlineText(61_000), '01:01 left')
})

void test('FR-34: the clock runs from the first event until the run ends, read from a passed clock', () => {
  assert.equal(runClockMs(emptyRun, 5), 0)
  const live = reduceAll([
    made(1, { type: 'RUN_STARTED', agent: 'a', version: '1', mode: 'fakes', threadId: 't' }),
  ])
  assert.equal(runClockMs(live, 1001 + 500), 500)
  assert.equal(runClockMs(live, 0), 0)
  const done = reduceAll([made(2, { type: 'RUN_FINISHED', outcome: 'completed' })], live)
  assert.equal(runClockMs(done, 999_999), 1)
  assert.equal(clockText(65_000), '01:05')
})

void test('FR-34: the step counter counts settled steps of those seen', () => {
  const run = reduceAll(refundEvents())
  assert.deepEqual(stepCount(run), { settled: 15, seen: 15 })
  assert.deepEqual(stepCount(emptyRun), { settled: 0, seen: 0 })
})

void test('FR-39: the pending approval is found while it holds', () => {
  const events = refundEvents()
  const held = reduceAll(events.slice(0, 35))
  assert.equal(pendingApproval(held)?.path, 'largeRefund')
  assert.equal(pendingApproval(reduceAll(events)), undefined)
  assert.equal(approvalOf(held, 'largeRefund')?.status, 'pending')
})

void test('FR-45: the stated sentence comes from the run, else from a failed, stopped or parked step', () => {
  const error = reduceAll([made(1, { type: 'RUN_ERROR', message: 'gone\nstack' })])
  assert.equal(stoppedSentence(error), 'gone')
  const failed = reduceAll([
    made(1, {
      type: 'STEP_FINISHED',
      stepName: 's',
      step: stepRef('s'),
      status: 'failed',
      error: 'nope',
    }),
  ])
  assert.equal(stoppedSentence(failed), 'nope')
  const gate = reduceAll([
    custom(1, 'gate.stopped', {
      step: stepRef('g'),
      action: { action: 'stop', reason: 'not this' },
    }),
    made(2, { type: 'STEP_FINISHED', stepName: 'g', step: stepRef('g'), status: 'stopped' }),
  ])
  assert.equal(stoppedSentence(gate), 'not this')
  const bare = reduceAll([
    made(1, { type: 'STEP_FINISHED', stepName: 'g', step: stepRef('g'), status: 'stopped' }),
  ])
  assert.equal(stoppedSentence(bare), undefined)
  assert.equal(stoppedSentence(emptyRun), undefined)
})

void test('FR-48: spend, duration and values read as text', () => {
  assert.equal(moneyText(0.0035, 'EUR'), '0.0035 EUR')
  assert.equal(moneyText(1), '1.0000')
  assert.equal(moneyText(null), 'no spend')
  assert.equal(moneyText(undefined), 'no spend')
  assert.equal(durationText(12), '12 ms')
  assert.equal(durationText(62_000), '01:02')
  assert.equal(valueText('plain'), 'plain')
  assert.equal(valueText({ a: 1 }), '{\n  "a": 1\n}')
})

void test('AC-26: hold, answer, finish and failure each have one polite sentence', () => {
  const events = refundEvents()
  assert.equal(announcement(emptyRun), '')
  assert.equal(announcement(reduceAll(events.slice(0, 2))), 'The run is going.')
  assert.equal(announcement(reduceAll(events.slice(0, 35))), 'The run is holding at the approval.')
  assert.equal(
    announcement(reduceAll(events.slice(0, 37))),
    'The approval was answered, and the run goes on.',
  )
  assert.equal(announcement(reduceAll(events)), 'The run finished.')
  const failed = reduceAll([made(1, { type: 'RUN_ERROR', message: 'x' })])
  assert.equal(announcement(failed), 'The run failed.')
})

void test('FR-39: a hold names its step, and what the camera follows is the hold or the latest step', () => {
  const events = refundEvents()
  assert.equal(holdPath(events[32] as never), 'largeRefund')
  assert.equal(holdPath(events[0] as never), undefined)
  assert.equal(activePath(reduceAll(events.slice(0, 9))), 'lookups.order')
  assert.equal(activePath(reduceAll(events.slice(0, 35))), 'largeRefund')
  assert.equal(activePath(reduceAll(events)), undefined)
})

void test('AC-4: a stopped step says its own sentence, and one with neither says nothing', () => {
  const stepOf = (fields: object) => ({ ...emptyRun.steps.none, path: 's', ...fields })
  const run = (fields: object) => ({
    ...emptyRun,
    order: ['missing', 's'],
    steps: { s: stepOf(fields) },
  })
  assert.equal(
    stoppedSentence(run({ status: 'stopped', sentence: 'held back' }) as never),
    'held back',
  )
  assert.equal(stoppedSentence(run({ status: 'parked', error: 'unknown' }) as never), 'unknown')
  assert.equal(stoppedSentence(run({ status: 'failed' }) as never), undefined)
  assert.equal(stoppedSentence(run({ status: 'done' }) as never), undefined)
})
