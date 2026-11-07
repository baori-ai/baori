import assert from 'node:assert/strict'
import { test } from 'node:test'

import { pointAlong, pulseFrames } from '../src/diagram/pulse.js'

void test('FR-29: a pulse moves by transform along the routed line, spaced by distance', () => {
  const frames = pulseFrames([
    { x: 0, y: 0 },
    { x: 30, y: 0 },
    { x: 30, y: 10 },
  ])
  assert.deepEqual(
    frames.map(({ offset }) => offset),
    [0, 0.75, 1],
  )
  assert.equal(frames[0]?.transform, 'translate(0px, 0px)')
  assert.equal(frames[2]?.transform, 'translate(30px, 10px)')
})

void test('FR-29: a line of no length stays at its start', () => {
  assert.deepEqual(
    pulseFrames([{ x: 1, y: 1 }]).map(({ offset }) => offset),
    [0],
  )
})

void test('FR-29: a line with no points has no pulse', () => {
  assert.deepEqual(pulseFrames([]), [])
})

void test('FR-30: a point along a line of one point stays on it', () => {
  assert.deepEqual(pointAlong([{ x: 3, y: 4 }], 2), { x: 3, y: 4 })
})

void test('FR-30: a point along a line never runs off its last span', () => {
  const line = [
    { x: 0, y: 0 },
    { x: 10, y: 0 },
  ]
  assert.deepEqual(pointAlong(line, 4), { x: 6, y: 0 })
  assert.deepEqual(pointAlong(line, 40), { x: 0, y: 0 })
  assert.deepEqual(pointAlong([], 4), { x: 0, y: 0 })
  assert.deepEqual(
    pointAlong(
      [
        { x: 2, y: 2 },
        { x: 2, y: 2 },
      ],
      4,
    ),
    { x: 2, y: 2 },
  )
})
