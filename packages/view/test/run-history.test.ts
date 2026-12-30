import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Step } from '@baori/contract'

import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun } from '../src/state/run-state.js'
import {
  chipLabel,
  fromOf,
  matchesText,
  rowOfFound,
  rowOfRun,
  runHistory,
  startedAt,
  statusWords,
  tookWords,
  watchWord,
  whyStopped,
  type HistoryRow,
} from '../src/state/search/run-history.js'
import { stepSquares } from '../src/state/search/step-squares.js'
import { made, refundEvents, stepRef } from './events-support.js'
import { plan } from './page-support.js'

const row = (id: string, created: string, more: Partial<HistoryRow> = {}): HistoryRow => ({
  id,
  agent: 'refund',
  status: 'completed',
  created,
  ...more,
})

const rowA = row('run_a', '2026-12-01T00:00:00Z')
const rowB = row('run_b', '2026-12-03T00:00:00Z', { errorCode: 'BUDGET_SPENT' })
const rowC = row('run_c', '2026-12-02T00:00:00Z', { agent: 'mail', status: 'waiting' })
const rows = [rowA, rowB, rowC]

void test('AC-18 FR-5: runs that need you sit on top, the rest newest first', () => {
  const list = runHistory(rows, new Set(['run_c']), '')
  assert.deepEqual(
    list.needs.map(({ id }) => id),
    ['run_c'],
  )
  assert.deepEqual(
    list.rest.map(({ id }) => id),
    ['run_b', 'run_a'],
  )
})

void test('AC-19: the search box filters only loaded rows by run id, agent and error words', () => {
  assert.deepEqual(
    runHistory(rows, new Set(), 'budget').rest.map(({ id }) => id),
    ['run_b'],
  )
  assert.equal(matchesText(rowC, 'MAIL run_c'), true)
  assert.equal(matchesText(row('x', ''), 'nothing'), false)
  assert.equal(runHistory(rows, new Set(), 'zzz').rest.length, 0)
})

void test('AC-18: time choices map onto the guard search from filter', () => {
  const now = new Date('2026-12-04T15:30:00Z')
  assert.equal(fromOf('', now), '')
  assert.equal(fromOf('today', now), '2026-12-04T00:00:00.000Z')
  assert.equal(fromOf('week', now), '2026-11-28T00:00:00.000Z')
  assert.equal(fromOf('month', now), '2026-11-05T00:00:00.000Z')
})

void test('AC-20 AC-21: the drawer names why the run stopped and offers replay or watch', () => {
  assert.equal(whyStopped(rowB, 'The budget ran out'), 'BUDGET_SPENT: The budget ran out')
  assert.equal(whyStopped(rowB, undefined), 'BUDGET_SPENT')
  assert.equal(whyStopped(rowA, undefined), 'It finished every step.')
  assert.equal(
    whyStopped(row('s', '', { status: 'stopped' }), undefined),
    'A person or a control stopped it.',
  )
  assert.equal(whyStopped(row('w', '', { status: 'failed' }), undefined), 'It failed.')
  assert.match(whyStopped(row('q', '', { status: 'queued' }), undefined), /^Pause is in force/)
  assert.equal(whyStopped(row('o', '', { status: 'odd' }), undefined), 'It is odd.')
  assert.equal(watchWord('waiting'), 'Watch it live')
  assert.equal(watchWord('completed'), 'Replay in the living view')
  assert.deepEqual(
    rowOfRun({
      id: 'r',
      agent: 'a',
      state: 'running',
      created: 'c',
      durationMs: 4,
      spend: null,
      pendingApprovals: 0,
    }),
    { id: 'r', agent: 'a', status: 'running', created: 'c', durationMs: 4 },
  )
  const cost = { amount: 0, tokens: 0, called: false }
  assert.deepEqual(rowOfFound({ id: 'f', agent: 'a', state: 'failed', created: 'c', cost }), {
    id: 'f',
    agent: 'a',
    status: 'failed',
    created: 'c',
  })
  assert.equal(
    rowOfFound({ id: 'f', agent: 'a', state: 'failed', created: 'c', cost, errorCode: 'E' })
      .errorCode,
    'E',
  )
})

void test('AC-20: one square per numbered step, from the plan and one events read', () => {
  const run = reduceAll(refundEvents())
  const squares = stepSquares(plan.steps, run)
  assert.equal(squares.length > 0, true)
  assert.deepEqual(
    squares.map(({ number }) => number),
    squares.map((_, at) => at + 1),
  )
  assert.ok(
    squares.every(({ state }) =>
      ['done', 'not needed', 'waiting', 'failed', 'not reached'].includes(state),
    ),
  )
  assert.ok(stepSquares(plan.steps, emptyRun).every(({ state }) => state === 'not reached'))
  const reached = stepSquares(undefined, run)
  assert.equal(reached.length, Object.keys(run.steps).length)
  const group = { id: 'g', kind: 'parallel', steps: [{ id: 'x', kind: 'tool' }] } as unknown as Step
  assert.deepEqual(
    stepSquares([group], emptyRun).map(({ path }) => path),
    ['g.x'],
  )
})

void test('AC-18: the status chips and rows speak plain words with counts, never raw state keys', () => {
  const rows = [
    { id: 'a', agent: 'refund', status: 'failed', created: '2026-12-01T00:00:00Z' },
    { id: 'b', agent: 'refund', status: 'completed', created: '2026-12-02T00:00:00Z' },
    { id: 'c', agent: 'refund', status: 'completed', created: '2026-12-03T00:00:00Z' },
  ]
  assert.equal(chipLabel('', rows), 'All 3')
  assert.equal(chipLabel('completed', rows), 'Finished 2')
  assert.equal(chipLabel('waiting', rows), 'Needs you 0')
  assert.deepEqual(statusWords('failed'), { word: 'Failed', icon: 'alert' })
  assert.equal(statusWords('odd').word, 'odd')
  assert.equal(chipLabel('queued', rows), 'Queued for later 0')
  assert.deepEqual(
    ['held', 'skipped'].map((status) => statusWords(status).word),
    ['Held', 'Skipped'],
  )
  assert.equal(tookWords(63_000), '1 min')
  assert.equal(tookWords(4_200), '4 s')
  assert.equal(tookWords(undefined), '')
})

void test('AC-20: without the plan a reached step with no title is named by its id', () => {
  const untitled = reduceAll([
    made(1, { type: 'STEP_STARTED', stepName: 'lookup', step: stepRef('lookup') }),
  ])
  assert.deepEqual(stepSquares(undefined, untitled), [
    { number: 1, path: 'lookup', title: 'lookup', state: 'waiting' },
  ])
})

void test('a row keeps who started its run, from the list and from the search, and a start nobody kept says so', () => {
  const actor = { kind: 'api-key', name: 'desk' }
  const kept = {
    id: 'run_a',
    agent: 'refund',
    state: 'completed',
    created: '2026-12-01T09:05:00Z',
    actor,
  }
  assert.deepEqual(
    rowOfRun({ ...kept, durationMs: 1, spend: null, pendingApprovals: 0 }).actor,
    actor,
  )
  const cost = { amount: 0, tokens: 0, called: false }
  assert.deepEqual(rowOfFound({ ...kept, cost }).actor, actor)
  assert.equal(startedAt(kept.created), '2026-12-01 09:05')
  assert.equal(startedAt(''), 'not recorded')
})
