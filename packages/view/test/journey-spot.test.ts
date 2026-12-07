import assert from 'node:assert/strict'
import { test } from 'node:test'

import { journeyGraph } from '../src/diagram/journey/journey-graph.js'
import { around, spotClass, spotOf } from '../src/diagram/journey/spot.js'
import {
  ROW_LEAST,
  rowsFrame,
  spotCap,
  spotFrame,
  WHOLE_LEAST,
} from '../src/diagram/journey/spot-frame.js'
import { planGraph } from '../src/diagram/plan-picture.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { emptyRun, type RunState } from '../src/state/run-state.js'
import { refundEvents, refundPlan } from './events-support.js'

const graph = journeyGraph(planGraph(refundPlan(), new Set(['fraud'])))
const done = reduceAll(refundEvents())
const ids = (kind: string, focus: string, run: RunState = done): readonly string[] =>
  [...spotOf(graph, { kind, focus }, run).ids].sort()

void test('AC-2: the enter beat frames the entry and the first step', () => {
  assert.deepEqual(ids('enter', 'entry'), ['customerNotes', 'entry'])
})

void test('AC-2: a step, a gate and a decision frame their own node', () => {
  assert.deepEqual(ids('step', 'type'), ['type'])
  assert.deepEqual(ids('gate', 'unlessType'), ['unlessType'])
  assert.deepEqual(ids('decision', 'largeRefund'), ['largeRefund'])
})

void test('AC-2: a parallel beat frames the group and both branches', () => {
  assert.deepEqual(ids('parallel', 'lookups'), ['lookups', 'lookups.customer', 'lookups.order'])
})

void test('AC-2: dive, inner and surface frame the sub-agent and its steps', () => {
  const inside = ['fraud', 'fraud.history', 'fraud.verdict']
  assert.deepEqual(ids('dive', 'fraud'), inside)
  assert.deepEqual(ids('inner', 'fraud.history'), inside)
  assert.deepEqual(ids('surface', 'fraud'), inside)
})

void test('AC-2: a completed finish frames the last two steps and the output', () => {
  assert.deepEqual(ids('finish', 'end'), ['output', 'refundIssued', 'secondContact'])
})

void test('AC-2: a stopped finish frames the step that stopped the run', () => {
  assert.deepEqual(ids('finish', 'end', { ...emptyRun, stoppedBy: 'unlessFraudOk' }), [
    'unlessFraudOk',
  ])
  const failed = { ...done, steps: { refund: { ...done.steps.refund, status: 'failed' } } }
  assert.deepEqual(ids('finish', 'end', failed as RunState), ['refund'])
})

void test('AC-2: a focus on all, or on a path with no node, frames the whole drawing', () => {
  assert.equal(spotOf(graph, { kind: 'title', focus: 'all' }, done).rect, undefined)
  assert.equal(spotOf(graph, { kind: 'step', focus: 'nowhere' }, done).rect, undefined)
  assert.equal(around([]), undefined)
})

void test('AC-2: the rectangle wraps every node in the spot', () => {
  const rect = spotOf(graph, { kind: 'enter', focus: 'entry' }, done).rect
  const entry = graph.nodes.find(({ id }) => id === 'entry')
  const first = graph.nodes.find(({ id }) => id === 'customerNotes')
  assert.ok(rect !== undefined && entry !== undefined && first !== undefined)
  assert.equal(rect.x, entry.x)
  assert.equal(rect.x + rect.width, first.x + first.width)
})

void test('a node is in the spot, around it as its frame, dimmed, or plain with no spot', () => {
  const spotlit = spotOf(graph, { kind: 'inner', focus: 'fraud.history' }, done)
  const inner = { ids: new Set(['fraud.history']), ...(spotlit.rect && { rect: spotlit.rect }) }
  assert.equal(spotClass('fraud.history', inner), 'is-spot')
  assert.equal(spotClass('fraud', inner), 'is-around')
  assert.equal(spotClass('type', inner), 'is-dim')
  assert.equal(spotClass('type', { ids: new Set() }), '')
})

const rect = { x: 400, y: 100, width: 152, height: 96 }
const centre = (frame: { scale: number; x: number; y: number }): readonly number[] => [
  frame.x + (rect.x + rect.width / 2) * frame.scale,
  frame.y + (rect.y + rect.height / 2) * frame.scale,
]

void test('AC-3: the spot lands on the stage centre at 1280x720 and 1920x1080', () => {
  for (const room of [
    { width: 1280, height: 720 },
    { width: 1920, height: 1080 },
  ]) {
    const [x = 0, y = 0] = centre(spotFrame(rect, room))
    assert.ok(Math.abs(x - room.width / 2) < 1e-9)
    assert.ok(Math.abs(y - room.height / 2) < 1e-9)
  }
})

void test('AC-3: the scale is capped at 1.5 per 1280 px of width and never over the fit', () => {
  assert.equal(spotCap(1280), 1.5)
  assert.equal(spotCap(1920), 2.25)
  assert.equal(spotCap(400), 1)
  assert.equal(spotCap(4000), 2.6)
  assert.equal(spotFrame(rect, { width: 1280, height: 720 }).scale, 1.5)
  assert.equal(spotFrame(rect, { width: 1920, height: 1080 }).scale, 2.25)
  const wide = { x: 0, y: 0, width: 1200, height: 96 }
  assert.equal(spotFrame(wide, { width: 800, height: 600 }).scale, (0.94 * 800) / 1500)
  const tall = { x: 0, y: 0, width: 100, height: 900 }
  assert.equal(spotFrame(tall, { width: 1920, height: 600 }).scale, (0.86 * 600) / 1000)
})

void test('AC-3: before the stage is measured the frame is scale 1 at the origin', () => {
  assert.deepEqual(spotFrame(rect, { width: 0, height: 720 }), { scale: 1, x: 0, y: 0 })
})

void test('AC-51: the rows camera keeps a readable scale on a step and never shrinks the whole plan under the floor', () => {
  const drawing = { width: 1400, height: 1500 }
  const room = { width: 900, height: 640 }
  const step = rowsFrame(drawing, room, { rect })
  assert.equal(step.scale, ROW_LEAST)
  const [x = 0, y = 0] = centre(step)
  assert.ok(Math.abs(x - room.width / 2) < 1e-9 && Math.abs(y - room.height / 2) < 1e-9)
  const whole = rowsFrame(drawing, room, { rect: undefined })
  assert.equal(whole.scale, WHOLE_LEAST)
  assert.equal(whole.y, 0)
  assert.equal(rowsFrame({ width: 400, height: 300 }, room, { rect: undefined }).scale, 1.25)
  assert.deepEqual(rowsFrame(drawing, { width: 0, height: 640 }, { rect }), {
    scale: 1,
    x: 0,
    y: 0,
  })
})
