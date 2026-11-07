import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  fittedFrame,
  followFrame,
  hasOffStage,
  NO_PAN,
  nodeOfPath,
  reinedPan,
} from '../src/diagram/stage/frame.js'
import type { GraphNode } from '../src/diagram/plan-graph.js'

const drawing = { width: 2400, height: 500 }
const wide = { width: 1600, height: 900 }
const aim = { x: 1200, y: 200, width: 100, height: 100 }

void test('AC-50: with the panel closed the whole drawing fits, centred, using all the padding-free room', () => {
  const frame = fittedFrame(drawing, wide)
  assert.equal(frame.scale, 1600 / 2400)
  assert.equal(frame.x, 0)
  assert.equal(frame.y, (900 - 500 * frame.scale) / 2)
})

void test('AC-50: a small drawing fits no larger than the fitted limit, and a tall one fits its height', () => {
  assert.equal(fittedFrame({ width: 100, height: 100 }, wide).scale, 1.25)
  assert.equal(fittedFrame({ width: 100, height: 1800 }, wide).scale, 0.5)
})

void test('AC-50: before the stage is measured the drawing keeps its own size', () => {
  const none = { width: 0, height: 0 }
  assert.deepEqual(fittedFrame(drawing, none), { scale: 1, x: 0, y: 0 })
  assert.deepEqual(followFrame(drawing, none, { aim }), { scale: 1, x: 0, y: 0 })
})

void test('AC-51: with the panel open the aim sits at the centre of the stage', () => {
  const room = { width: 800, height: 900 }
  const { scale, x, y } = followFrame(drawing, room, { aim })
  assert.equal(x + (aim.x + aim.width / 2) * scale, 400)
  assert.equal(y + (aim.y + aim.height / 2) * scale, 450)
})

void test('AC-51: the scale never falls below readable and takes more of a tall stage', () => {
  assert.equal(followFrame(drawing, { width: 400, height: 300 }, { aim }).scale, 1)
  assert.equal(followFrame(drawing, { width: 400, height: 700 }, { aim }).scale, 1.12)
  assert.equal(followFrame(drawing, { width: 400, height: 2000 }, { aim }).scale, 1.25)
})

void test('AC-51: the frame stops at the edges of the drawing', () => {
  const room = { width: 800, height: 400 }
  const first = followFrame(drawing, room, { aim: { ...aim, x: 0, y: 0 } })
  assert.equal(first.x, 0)
  assert.equal(first.y, 0)
  const last = followFrame(drawing, room, { aim: { ...aim, x: 2300, y: 400 } })
  assert.equal(last.x, 800 - 2400)
  assert.equal(last.y, 400 - 500)
})

void test('AC-51: with no aim the frame starts at the entry, at the middle of the height', () => {
  const room = { width: 800, height: 400 }
  const { x, y } = followFrame(drawing, room, { aim: undefined })
  assert.equal(x, 0)
  assert.equal(y, 400 / 2 - 500 / 2)
})

void test('AC-51: a drawing that fits in the frame is centred, whatever the aim', () => {
  const { x } = followFrame({ width: 200, height: 100 }, wide, { aim })
  assert.equal(x, (1600 - 200 * 1.25) / 2)
})

void test('AC-52: a pan moves the frame, and a push past the edge stores nothing up', () => {
  const room = { width: 800, height: 900 }
  const middle = followFrame(drawing, room, { aim })
  const moved = followFrame(drawing, room, { aim, pan: { x: -50, y: 0 } })
  assert.equal(moved.x, middle.x - 50)
  assert.deepEqual(reinedPan(drawing, room, { aim, pan: { x: -50, y: 0 } }), { x: -50, y: 0 })
  const pushed = reinedPan(drawing, room, { aim, pan: { x: 99_999, y: 0 } })
  assert.equal(followFrame(drawing, room, { aim, pan: pushed }).x, 0)
  assert.equal(pushed.x, -middle.x)
})

void test('AC-52: off stage is said only when part of the drawing is off stage', () => {
  const room = { width: 800, height: 900 }
  assert.equal(hasOffStage(drawing, room, followFrame(drawing, room, { aim })), true)
  assert.equal(hasOffStage(drawing, wide, fittedFrame(drawing, wide)), false)
  assert.equal(hasOffStage({ width: 10, height: 1000 }, wide, { scale: 1, ...NO_PAN }), true)
})

void test('AC-51: a path inside a collapsed frame aims at the frame', () => {
  const node = { id: 'fraud', path: 'fraud', kind: 'step', x: 0, y: 0, width: 1, height: 1 }
  const nodes = [node as GraphNode]
  assert.equal(nodeOfPath(nodes, 'fraud.score.inner')?.id, 'fraud')
  assert.equal(nodeOfPath(nodes, 'fraud')?.id, 'fraud')
  assert.equal(nodeOfPath(nodes, 'other'), undefined)
  assert.equal(nodeOfPath(nodes, undefined), undefined)
})
