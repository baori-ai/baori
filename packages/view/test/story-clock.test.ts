import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  beatAt,
  extendClock,
  landedAt,
  nextChangeAt,
  pause,
  play,
  settle,
  settledAt,
  startClock,
  stepBy,
  stepTo,
  timeAt,
  toggle,
  withSpeed,
} from '../src/state/story/story-clock.js'

const timeline = [
  { start: 0, travel: 900, duration: 3900, to: 1 },
  { start: 3900, travel: 900, duration: 3650, to: 4 },
  { start: 7550, travel: 0, duration: 3750, to: 6 },
]
const END = 11300

void test('AC-12: t advances at speed times elapsed while playing and holds while paused', () => {
  const clock = startClock(END, 1000)
  assert.equal(timeAt(clock, 1500), 500)
  const paused = pause(clock, 2000)
  assert.equal(timeAt(paused, 9000), 1000)
  const again = play(paused, 9000)
  assert.equal(timeAt(again, 9000), 1000)
  assert.equal(timeAt(again, 9400), 1400)
  assert.equal(timeAt(toggle(toggle(again, 9400), 9800), 10_000), 1600)
})

void test('AC-12: speed changes while paused and mid-travel keep t continuous', () => {
  const clock = startClock(END, 0)
  const faster = withSpeed(clock, 2, 400)
  assert.equal(timeAt(faster, 400), 400)
  assert.equal(timeAt(faster, 600), 800)
  const paused = withSpeed(pause(faster, 600), 0.5, 5000)
  assert.equal(timeAt(paused, 5000), 800)
  const slow = play(paused, 6000)
  assert.equal(timeAt(slow, 6000), 800)
  assert.equal(timeAt(slow, 7000), 1300)
})

void test('AC-13: t at a beat start belongs to that beat, at or past the end it is the last beat and the clock stops', () => {
  assert.equal(beatAt(timeline, 0), 0)
  assert.equal(beatAt(timeline, 3899), 0)
  assert.equal(beatAt(timeline, 3900), 1)
  assert.equal(beatAt(timeline, END), 2)
  assert.equal(beatAt(timeline, END + 5000), 2)
  assert.equal(beatAt([], 10), -1)
  const clock = startClock(END, 0)
  assert.equal(timeAt(clock, END + 5000), END)
  const stopped = settle(clock, END + 5000)
  assert.equal(stopped.playing, false)
  assert.equal(settle(clock, 10), clock)
  assert.equal(play(stopped, END + 6000).playing, false)
  assert.equal(startClock(0, 0).playing, false)
})

void test('AC-13: stepping lands on the settled moment, and past either end it is a no-op', () => {
  assert.equal(settledAt(timeline, 1), 4800)
  assert.equal(settledAt(timeline, 9), 0)
  const clock = startClock(END, 0)
  const next = stepBy(clock, timeline, { by: 1, now: 100 })
  assert.equal(timeAt(next, 100), 4800)
  assert.equal(timeAt(stepBy(next, timeline, { by: -1, now: 100 }), 100), 900)
  const last = stepTo(clock, timeline, { index: 2, now: 0 })
  assert.equal(timeAt(last, 0), 7550)
  assert.equal(stepBy(last, timeline, { by: 1, now: 0 }), last)
  assert.equal(stepTo(clock, timeline, { index: -1, now: 0 }), clock)
})

void test('AC-14: a beat lands exactly at its start plus travel, and the next change follows it', () => {
  assert.equal(landedAt(timeline, 0), 0)
  assert.equal(landedAt(timeline, 899), 0)
  assert.equal(landedAt(timeline, 900), 1)
  assert.equal(landedAt(timeline, 4800), 4)
  assert.equal(landedAt(timeline, 7550), 6)
  assert.equal(nextChangeAt(timeline, 0), 900)
  assert.equal(nextChangeAt(timeline, 900), 3900)
  assert.equal(nextChangeAt(timeline, 3900), 4800)
  assert.equal(nextChangeAt(timeline, 4800), 7550)
  assert.equal(nextChangeAt(timeline, 7550), undefined)
})

void test('AC-1: a clock that reached its end plays on when the story grows', () => {
  const ended = settle(startClock(1000, 0), 1500)
  assert.equal(ended.playing, false)
  const grown = extendClock(ended, { end: 3000, back: 1000 }, 2000)
  assert.equal(grown.playing, true)
  assert.equal(timeAt(grown, 2500), 1500)
})

void test('AC-1: a paused clock stays paused at the same time when the story grows', () => {
  const paused = pause(startClock(1000, 0), 400)
  const grown = extendClock(paused, { end: 3000, back: 1000 }, 900)
  assert.equal(grown.playing, false)
  assert.equal(timeAt(grown, 5000), 400)
})

void test('AC-1: an open clock that ran past the known beats steps back to where the new ones begin', () => {
  const open = startClock(Number.POSITIVE_INFINITY, 0)
  assert.equal(timeAt(open, 9000), 9000)
  const grown = extendClock(open, { end: 4000, back: 2500 }, 9000)
  assert.equal(timeAt(grown, 9000), 2500)
  assert.equal(timeAt(grown, 9500), 3000)
})
