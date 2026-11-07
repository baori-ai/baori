import assert from 'node:assert/strict'
import { test } from 'node:test'

import { liveCardRun, liveCardRun, READING_PACE_MS, replaySchedule } from '../src/state/replay.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { refundEvents } from './events-support.js'
import { tokenValue } from './tokens-support.js'

void test('FR-48: the replay pace equals --duration-slow', () => {
  assert.equal(`${String(READING_PACE_MS)}ms`, tokenValue('--duration-slow'))
})

void test('AC-30: a replay gives the same final state as the live events, zero tokens', () => {
  const events = refundEvents()
  const beats = replaySchedule(events)
  assert.deepEqual(reduceAll(beats.map(({ event }) => event)), reduceAll(events))
})

void test('FR-48: the schedule rises only on what the reader can see', () => {
  const beats = replaySchedule(refundEvents().slice(0, 4))
  assert.deepEqual(
    beats.map(({ atMs }) => atMs),
    [0, READING_PACE_MS, 2 * READING_PACE_MS, 2 * READING_PACE_MS],
  )
})

void test('FR-48: a run holding an approval or a write, or still going, opens live and not as a replay', () => {
  assert.equal(liveCardRun('completed', 1), true)
  assert.equal(liveCardRun('waiting', 0), true)
  assert.equal(liveCardRun('parked', 0), true)
  assert.equal(liveCardRun('running', 0), true)
  assert.equal(liveCardRun('completed', 0), false)
})

void test('FR-48: a run with a pending approval or a live state opens live, a finished one replays', () => {
  assert.equal(liveCardRun('completed', 1), true)
  assert.equal(liveCardRun('waiting', 0), true)
  assert.equal(liveCardRun('parked', 0), true)
  assert.equal(liveCardRun('running', 0), true)
  assert.equal(liveCardRun('failed', 0), false)
})
