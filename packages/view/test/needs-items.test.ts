import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  boundTo,
  eyebrowOf,
  needsItems,
  nextItem,
  openCount,
  YES_WORDS,
} from '../src/state/needs/needs-items.js'
import type { ParkedRow, PendingRow, RunRow } from '../src/state/run-rows.js'

const run = (id: string, more: Partial<RunRow> = {}): RunRow => ({
  id,
  agent: 'support',
  state: 'waiting',
  created: `2026-12-04T10:0${id.slice(-1)}:00Z`,
  durationMs: 0,
  spend: null,
  pendingApprovals: 0,
  ...more,
})

const approval = (runId: string, more: Partial<PendingRow> = {}): PendingRow => ({
  id: `a-${runId}`,
  runId,
  path: 'refund',
  revision: 1,
  approvers: ['finance'],
  ...more,
})

const at = <T>(list: readonly T[], index: number): T => {
  const found = list[index]
  assert.ok(found !== undefined)
  return found
}

const parkedWrite: ParkedRow = {
  runId: 'r3',
  step: 'send',
  tool: 'mail',
  operationId: 'op',
  unknown: 'timeout',
}

const four = needsItems(
  [approval('r1'), approval('r4', { path: 'learn', approvers: ['approve-lessons'] })],
  [parkedWrite],
  [run('r1'), run('r2', { reason: 'budget' }), run('r3'), run('r4'), run('r5', { state: 'done' })],
)

void test('AC-5 FR-3: an approval, a budget park, a parked write and a lesson approval on four runs are listed', () => {
  assert.deepEqual(
    four.map((need) => [need.kind, need.runId, need.path]),
    [
      ['lesson', 'r4', 'learn'],
      ['parked', 'r3', 'send'],
      ['budget', 'r2', ''],
      ['approval', 'r1', 'refund'],
    ],
  )
  assert.equal(eyebrowOf(at(four, 0)), 'support · learn · Lesson')
  assert.equal(eyebrowOf(at(four, 2)), 'support · Budget')
  assert.equal(four[1]?.title, 'Did this write happen?')
})

void test('AC-6: the badge count is the number of open items in the same list', () => {
  assert.equal(openCount(four), four.length)
  const answered = needsItems([approval('r1', { status: 'approved' })], [], [run('r1')])
  assert.equal(openCount(answered), 0)
  const unknownRun = needsItems([approval('r9')], [], [])
  assert.equal(eyebrowOf(at(unknownRun, 0)), 'refund · Approval')
})

void test('AC-15: Next question picks the item after, else the first other one, else none', () => {
  assert.equal(nextItem(four, four[0]?.key)?.key, four[1]?.key)
  assert.equal(nextItem(four, four[3]?.key)?.key, four[0]?.key)
  assert.equal(nextItem(four, 'gone')?.key, four[0]?.key)
  assert.equal(nextItem([at(four, 0)], four[0]?.key), undefined)
})

void test('AC-10: an answer is bound to the run the shared model shows', () => {
  assert.equal(boundTo(four[0], 'r4'), true)
  assert.equal(boundTo(four[0], 'r1'), false)
  assert.equal(boundTo(undefined, 'r1'), false)
  assert.match(YES_WORDS.approval, /^Yes lets/)
})
