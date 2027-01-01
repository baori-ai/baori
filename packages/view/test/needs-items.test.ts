import assert from 'node:assert/strict'
import { test } from 'node:test'

import { boundTo } from '../src/state/needs/need-loaded.js'
import {
  eyebrowOf,
  needsItems,
  nextItem,
  openCount,
  needsItemsFor,
  outcomeOf,
  YES_WORDS,
} from '../src/state/needs/needs-items.js'
import { refundPlan } from './events-support.js'
import type { ParkedRow, PendingRow, RunRow } from '../src/state/run-rows.js'
import { emptyRun } from '../src/state/run-state.js'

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
  assert.equal(eyebrowOf(at(four, 0)), 'Support agent · Lesson')
  assert.equal(eyebrowOf(at(four, 2)), 'Support agent · Budget')
  assert.equal(four[1]?.title, 'Did this write happen?')
})

void test('AC-6: the badge count is the number of open items in the same list', () => {
  assert.equal(openCount(four), four.length)
  const answered = needsItems([approval('r1', { status: 'approved' })], [], [run('r1')])
  assert.equal(openCount(answered), 0)
  const unknownRun = needsItems([approval('r9')], [], [])
  assert.equal(eyebrowOf(at(unknownRun, 0)), 'Approval')
})

void test('AC-15: Next question picks the item after, else the first other one, else none', () => {
  assert.equal(nextItem(four, four[0]?.key)?.key, four[1]?.key)
  assert.equal(nextItem(four, four[3]?.key)?.key, four[0]?.key)
  assert.equal(nextItem(four, 'gone')?.key, four[0]?.key)
  assert.equal(nextItem([at(four, 0)], four[0]?.key), undefined)
})

void test('AC-10 AC-73: an answer is bound to the run the shared model shows, once its card has its data', () => {
  const listed = [approval('r4', { path: 'learn', approvers: ['approve-lessons'] })]
  const shown = (runId: string, approvals: readonly PendingRow[] = listed) => ({
    runId,
    run: emptyRun,
    approvals,
    parked: [],
  })
  assert.equal(boundTo(four[0], shown('r4')), true)
  assert.equal(boundTo(four[0], shown('r4', [])), false, 'no data yet: the loading line shows')
  assert.equal(boundTo(four[0], shown('r1')), false)
  assert.equal(boundTo(undefined, shown('r1')), false)
  assert.match(YES_WORDS.approval, /^Yes lets/)
})

void test('AC-5 FR-3: an item reads in plain words from the plan, never an id, kind key or step key', () => {
  const [item] = needsItemsFor(refundPlan())(
    [approval('r1', { path: 'largeRefund', expiresAt: '2026-12-06T10:00:00Z' })],
    [],
    [run('r1', { agent: 'refund' })],
  )
  assert.ok(item !== undefined)
  assert.equal(item.eyebrow, 'Refund agent · step 9 of 16 · When order total is over 100')
  assert.equal(item.title, 'Issue the refund, when order total is over 100?')
  assert.equal(item.expiresAt, '2026-12-06T10:00:00Z')
  assert.doesNotMatch(`${item.eyebrow} ${item.title}`, /largeRefund|APPROVAL|approval/)
  const other = needsItemsFor(refundPlan())([approval('r2')], [], [run('r2')])
  assert.equal(other[0]?.title, 'An agent asks for your yes or no')
  assert.equal(other[0].eyebrow, 'Support agent · Approval')
})

void test('AC-5 FR-3: a run parked at its budget is listed, and an approval with no approvers is a plain approval', () => {
  const items = needsItems(
    [{ id: 'a-r1', runId: 'r1', path: 'refund', revision: 1 }],
    [],
    [
      run('r1'),
      run('r2', { reason: 'budget', state: 'parked' }),
      run('r3', { reason: 'budget', state: 'running' }),
    ],
  )
  assert.deepEqual(
    items.map((need) => [need.kind, need.runId]),
    [
      ['budget', 'r2'],
      ['approval', 'r1'],
    ],
  )
})

void test('AC-5: a run whose version is gone is listed with what a person can do, and needs no card to load', () => {
  const gone = { reason: 'version-unavailable', state: 'parked' }
  const items = needsItems([], [], [run('r1', gone), run('r2', { ...gone, state: 'stopped' })])
  assert.deepEqual(
    items.map((need) => [need.kind, need.runId, need.title, need.eyebrow]),
    [['version', 'r1', 'A run can no longer go on', 'Support agent · Version gone']],
  )
  assert.equal(boundTo(items[0], { runId: 'r1', run: emptyRun, approvals: [], parked: [] }), true)
  assert.match(YES_WORDS.version, /Start the work again/)
  assert.match(YES_WORDS.version, /cancel/)
})

void test('AC-5: the outcome after an answer says what the person said and what happens now, per kind', () => {
  assert.match(
    outcomeOf('budget', undefined),
    /keeps the new limit, ends the run after this step or stops it/,
  )
  assert.match(outcomeOf('parked', undefined), /without doing the write twice/)
  assert.equal(outcomeOf('approval', 'declined'), 'You said no. The run stops at this step.')
  assert.equal(outcomeOf('lesson', 'approved'), 'You said yes. The agent goes on with this step.')
})
