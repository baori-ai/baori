import assert from 'node:assert/strict'
import { test } from 'node:test'

import { reduceAll } from '../src/state/reduce-run.js'
import { approvalOf, stepOf, eventsOf, refundEvents } from './events-support.js'

const STEPS = [
  'type',
  'unlessType',
  'lookups',
  'lookups.order',
  'lookups.customer',
  'fraud',
  'fraud.history',
  'fraud.verdict',
  'unlessFraudOk',
  'largeRefund',
  'fourEyes',
  'wait',
  'refund',
  'reply',
  'refundIssued',
]

void test('AC-2: the recorded stream gives the exact final state as data', () => {
  const run = reduceAll(refundEvents())
  assert.equal(run.status, 'completed')
  assert.equal(run.lastSeq, 59)
  assert.deepEqual(run.order, STEPS)
  const done = Object.values(run.steps).filter((step) => step.status === 'done')
  assert.equal(done.length, 14)
  assert.equal(stepOf(run, 'fourEyes')?.status, 'skipped')
  assert.equal(approvalOf(run, 'fourEyes')?.status, 'skipped')
  assert.equal(approvalOf(run, 'fourEyes')?.sentence, 'order total is not over 1000')
  const approval = approvalOf(run, 'largeRefund')
  assert.equal(approval?.status, 'approved')
  assert.equal(approval.by, 'sara@acme.example')
  assert.equal(approval.proposed.amount, 140)
  assert.equal(approval.approved?.amount, 120)
  assert.equal(approval.comment, 'Partial refund, the jacket can be kept.')
  assert.equal(run.hasOutput, true)
  assert.equal((run.output as { amount: number }).amount, 120)
  assert.deepEqual(run.unknown, [])
})

void test('AC-2: fourEyes is skipped because its order total is not over 1000, read from its event', () => {
  const events = refundEvents()
  const skipped = events.find(
    (event) => event.type === 'CUSTOM' && event.name === 'approval.skipped',
  ) as { value: { reason: string; step: { path: string } } } | undefined
  assert.equal(skipped?.value.step.path, 'fourEyes')
  assert.equal(skipped.value.reason, 'order total is not over 1000')
  const order = stepOf(reduceAll(events), 'lookups.order')?.output as { total: number }
  assert.equal(order.total, 140)
})

void test('AC-2: the steps carry the wire details the panel reads', () => {
  const run = reduceAll(refundEvents())
  assert.deepEqual(stepOf(run, 'lookups.order')?.input, { orderId: '1042' })
  assert.equal(stepOf(run, 'reply')?.hasInput, false)
  assert.equal(stepOf(run, 'refund')?.write?.operationId, 'op_01JX3K2')
})

void test('AC-2: a wait, a notice, a data class and an agent outcome are read from the stream', () => {
  const run = reduceAll(refundEvents())
  assert.equal(stepOf(run, 'wait')?.wait?.for, '10m')
  assert.equal(stepOf(run, 'wait')?.wait?.ended, true)
  assert.equal(stepOf(run, 'refundIssued')?.notify?.channel, 'slack')
  assert.deepEqual(stepOf(run, 'type')?.dataClasses, ['personal'])
  assert.equal(stepOf(run, 'fraud')?.agentOutcome, 'completed')
  assert.equal(approvalOf(run, 'largeRefund')?.expiresAt, 1793887200236)
})

void test('AC-4: the recorded expiry gives the stopped state with the event sentence', () => {
  const run = reduceAll(eventsOf('events-expired.jsonl'))
  assert.equal(run.status, 'stopped')
  assert.equal(run.stoppedBy, 'largeRefund')
  assert.equal(approvalOf(run, 'largeRefund')?.status, 'expired')
  assert.equal(approvalOf(run, 'largeRefund')?.sentence, 'no approval within 2 days')
  assert.equal(stepOf(run, 'largeRefund')?.status, 'stopped')
  assert.equal(stepOf(run, 'largeRefund')?.error, 'no approval within 2 days')
})
