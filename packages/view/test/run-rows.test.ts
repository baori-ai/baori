import assert from 'node:assert/strict'
import { test } from 'node:test'

import { calledModel, railRows, type RunRow } from '../src/state/run-rows.js'
import { runChoiceWords } from '../src/state/shell/run-choice.js'

const row = (id: string, fields: Partial<RunRow> = {}): RunRow => ({
  id,
  agent: 'refund',
  state: 'completed',
  created: '2026-11-06T00:00:00Z',
  durationMs: 1,
  spend: null,
  pendingApprovals: 0,
  ...fields,
})

const pending = (runId: string) => ({ id: `a-${runId}`, runId, path: 'ask', revision: 1 })
const parked = (runId: string) => ({ runId, step: 's', tool: 't', operationId: 'o', unknown: 'u' })

void test('AC-31: pending comes first, parked next, the rest newest first', () => {
  const newest = Array.from({ length: 100 }, (_, at) => row(`new${String(at)}`))
  const rows = railRows(newest, [pending('old-pending')], [parked('old-parked')])
  assert.equal(rows.length, 102)
  assert.equal(rows[0]?.id, 'old-pending')
  assert.equal(rows[0].rank, 'pending')
  assert.equal(rows[0].state, 'waiting')
  assert.equal(rows[0].pendingApprovals, 1)
  assert.equal(rows[1]?.id, 'old-parked')
  assert.equal(rows[1].rank, 'parked')
  assert.equal(rows[1].state, 'parked')
  assert.equal(rows[2]?.id, 'new0')
  assert.equal(rows[101]?.id, 'new99')
})

void test('AC-31: a listed run keeps its row when it is also pending or parked', () => {
  const rows = railRows(
    [row('a'), row('b', { spend: 1 }), row('c', { pendingApprovals: 2 })],
    [pending('b')],
    [parked('a')],
  )
  assert.deepEqual(
    rows.map(({ id, rank }) => [id, rank]),
    [
      ['b', 'pending'],
      ['c', 'pending'],
      ['a', 'parked'],
    ],
  )
  assert.equal(rows[0]?.spend, 1)
  assert.equal(rows[1]?.pendingApprovals, 2)
})

void test('AC-38: a row keeps the actor and the reason the guard gives', () => {
  const one = row('run_a', {
    actor: { kind: 'system', name: 'schedule:nightly-report' },
    reason: 'missed',
  })
  const [rail] = railRows([one], [], [])
  assert.deepEqual(
    [rail?.actor, rail?.reason],
    [{ kind: 'system', name: 'schedule:nightly-report' }, 'missed'],
  )
})

// @obligation AC-1502
void test('AC-1502: a held run under Emergency stop reads Held in the run picker, not Needs you', () => {
  const held = row('run_held', {
    state: 'held',
    pendingApprovals: 1,
    reason: 'Emergency stop is on',
  })
  const [rail] = railRows([held], [], [])
  assert.equal(rail?.rank, 'pending')
  assert.equal(rail.reason, 'Emergency stop is on')
  const words = runChoiceWords(rail)
  assert.match(words, / · Held · /u)
  assert.doesNotMatch(words, /Needs you/u)
  for (const state of ['stopped', 'queued']) {
    const [beaten] = railRows([row('run_b', { state, pendingApprovals: 1 })], [], [])
    assert.doesNotMatch(runChoiceWords(beaten ?? assert.fail('no row')), /Needs you/u)
  }
  const [waiting] = railRows([row('run_w', { state: 'waiting', pendingApprovals: 1 })], [], [])
  assert.match(runChoiceWords(waiting ?? assert.fail('no row')), / · Needs you · /u)
})

void test('a run called a real model only when its own record says so', () => {
  assert.equal(calledModel(row('live', { cost: { amount: 1, tokens: 5, called: true } })), true)
  assert.equal(calledModel(row('fakes', { cost: { amount: 0, tokens: 0, called: false } })), false)
  assert.equal(calledModel(row('old')), false)
  assert.equal(calledModel(undefined), false)
})
