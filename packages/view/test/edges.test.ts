import assert from 'node:assert/strict'
import { test } from 'node:test'

import { linePath, lineState, lockPoint } from '../src/diagram/edges.js'
import { OUTPUT, type GraphEdge } from '../src/diagram/plan-graph.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun } from '../src/state/run-state.js'
import { made, refundEvents, stepRef } from './events-support.js'

const edge = (owner: string): GraphEdge => ({
  id: 'e',
  kind: 'flow',
  from: 'a',
  to: owner,
  owner,
  lock: false,
  points: [
    { x: 0, y: 0 },
    { x: 100, y: 0 },
  ],
})

const started = reduceAll([made(1, { type: 'STEP_STARTED', stepName: 's', step: stepRef('s') })])

void test('FR-29: a line is dashed before its step runs', () => {
  assert.equal(lineState(edge('s'), emptyRun, true), 'dashed')
  assert.equal(lineState(edge(OUTPUT), emptyRun, true), 'dashed')
})

void test('FR-29: a line flows while its step runs on a live stream, and stops when the stream goes', () => {
  assert.equal(lineState(edge('s'), started, true), 'flowing')
  assert.equal(lineState(edge('s'), started, false), 'solid')
})

void test('FR-29: a line is solid once data went that way, and a skipped step leaves it dashed', () => {
  const run = reduceAll(refundEvents())
  assert.equal(lineState(edge('refund'), run, true), 'solid')
  assert.equal(lineState(edge(OUTPUT), run, true), 'solid')
  assert.equal(lineState(edge('fourEyes'), run, true), 'dashed')
})

void test('FR-29: a line path rounds its corners and an empty one is nothing', () => {
  assert.equal(linePath([]), '')
  assert.equal(
    linePath([
      { x: 0, y: 0 },
      { x: 10, y: 0 },
    ]),
    'M 0 0 L 10 0',
  )
  const bent = linePath([
    { x: 0, y: 0 },
    { x: 100, y: 0 },
    { x: 100, y: 100 },
  ])
  assert.match(bent, /^M 0 0 L 92 0 Q 100 0 100 8 L 100 100$/)
  assert.match(
    linePath([
      { x: 0, y: 0 },
      { x: 0, y: 0 },
      { x: 0, y: 5 },
    ]),
    /Q/,
  )
})

void test('FR-30: a lock sits on the end of its line, before the tool', () => {
  assert.deepEqual(lockPoint(edge('s')), { x: 68, y: 0 })
})
