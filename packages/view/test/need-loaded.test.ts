import assert from 'node:assert/strict'
import { test } from 'node:test'

import { approvalOfRow, needLoaded, withNeed } from '../src/state/needs/need-loaded.js'
import { needsItems, type NeedItem } from '../src/state/needs/needs-items.js'
import type { ParkedRow, PendingRow, RunRow } from '../src/state/run-rows.js'
import { emptyRun } from '../src/state/run-state.js'

const row: PendingRow = {
  id: 'apr_1',
  runId: 'run_1',
  path: 'largeRefund',
  revision: 2,
  approvers: ['lead'],
  shows: { customer: 'Ada', amount: 140 },
  proposed: { amount: 140 },
  canChange: ['amount'],
  expiresAt: '2099-01-01T00:00:00Z',
}

const runRow: RunRow = {
  id: 'run_1',
  agent: 'refund',
  state: 'waiting',
  created: '2026-12-04T10:00:00Z',
  durationMs: 0,
  spend: null,
  pendingApprovals: 1,
}

const parkedRow: ParkedRow = {
  runId: 'run_1',
  step: 'send',
  tool: 'mail',
  operationId: 'op',
  unknown: 'timeout',
}

const first = (items: readonly NeedItem[]): NeedItem => {
  const [need] = items
  assert.ok(need !== undefined)
  return need
}

const asked = first(needsItems([row], [], [runRow]))

const shown = (runId: string, approvals: readonly PendingRow[] = [row]) => ({
  runId,
  run: emptyRun,
  approvals,
  parked: [] as readonly ParkedRow[],
})

void test('AC-7 AC-8: an open approval from the polled list reads as the card reads it: found, proposed, changeable', () => {
  const approval = approvalOfRow(row)
  assert.equal(approval.id, 'apr_1')
  assert.equal(approval.status, 'pending')
  assert.deepEqual(approval.shows, { customer: 'Ada', amount: 140 })
  assert.deepEqual(approval.proposed, { amount: 140 })
  assert.deepEqual(approval.canChange, ['amount'])
  assert.deepEqual(approval.approvers, ['lead'])
  assert.equal(approval.expiresAt, Date.parse('2099-01-01T00:00:00Z'))
  assert.equal(approvalOfRow({ ...row, expiresAt: 'soon' }).expiresAt, undefined)
})

void test('AC-7 AC-10: the selected approval fills the shown run state only, and the run events win', () => {
  assert.equal(withNeed(shown('run_1'), asked).run.approvals.largeRefund?.id, 'apr_1')
  assert.equal(withNeed(shown('run_2'), asked).run.approvals.largeRefund, undefined)
  const told = { ...emptyRun, approvals: { largeRefund: { ...approvalOfRow(row), id: 'own' } } }
  assert.equal(
    withNeed({ ...shown('run_1'), run: told }, asked).run.approvals.largeRefund.id,
    'own',
  )
  const state = shown('run_1', [])
  assert.equal(withNeed(state, asked), state)
})

void test('AC-73: a question is loaded only once its card has its data', () => {
  assert.equal(needLoaded(shown('run_1'), asked), true)
  assert.equal(needLoaded(shown('run_1', []), asked), false)
  const parked = first(needsItems([], [parkedRow], [runRow]))
  assert.equal(needLoaded(shown('run_1'), parked), false)
  assert.equal(needLoaded({ ...shown('run_1'), parked: [parkedRow] }, parked), true)
  const budget = first(needsItems([], [], [{ ...runRow, reason: 'budget' }]))
  assert.equal(needLoaded(shown('run_1'), budget), false)
})
