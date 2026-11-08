import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildStory } from '../src/state/story/story.js'
import { PACES, timeBeats, timeBeatsReal, totalOf } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan } from './events-support.js'
import { APPROVED, boardRows, EXPIRED } from './story-support.js'
import { tokenValue } from './tokens-support.js'

const recordings = [
  { heading: APPROVED, events: refundEvents(), total: 84.6 },
  { heading: EXPIRED, events: eventsOf('events-expired.jsonl'), total: 66.8 },
] as const

void test('AC-3: AC-15: each refund beat starts at its storyboard start and the story ends at the table total', () => {
  for (const { heading, events, total } of recordings) {
    const story = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })
    assert.deepEqual(
      story.beats.map(({ start }) => (start / 1000).toFixed(1)),
      boardRows(heading).map(({ start }) => start),
      heading,
    )
    assert.equal((totalOf(story.beats) / 1000).toFixed(1), total.toFixed(1), heading)
    assert.equal(story.beats[0]?.duration, 6500)
    assert.equal(story.beats.at(-1)?.duration, 7500)
  }
})

void test('AC-9: normal travel and rest are the tokens, slow and fast are the beat model rows', () => {
  assert.equal(`${String(PACES.normal.travel)}ms`, tokenValue('--duration-travel'))
  assert.equal(`${String(PACES.normal.rest)}ms`, tokenValue('--duration-rest'))
  assert.deepEqual(PACES.slow, { travel: 1200, rest: 3600, hold: 12000 })
  assert.deepEqual(PACES.fast, { travel: 600, rest: 1500, hold: 6000 })
  assert.equal(PACES.normal.hold, 9000)
})

void test('AC-9: a decision beat at normal pace lasts its travel plus the 9 s hold', () => {
  const [timed] = timeBeats([{ kind: 'decision', focus: 'largeRefund', from: 0, to: 1 }], {
    pace: PACES.normal,
    reduced: false,
  })
  assert.deepEqual(timed && [timed.start, timed.travel, timed.duration], [0, 900, 9900])
})

void test('AC-10: reduced motion sets every travel to zero, keeps the hold, and keeps beats and captions', () => {
  for (const { events } of recordings) {
    const moving = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })
    const still = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: true })
    assert.ok(still.beats.every(({ travel }) => travel === 0))
    let sum = 0
    for (const beat of still.beats) {
      assert.equal(beat.start, sum)
      sum += beat.duration
    }
    const decision = still.beats.find(({ kind }) => kind === 'decision')
    assert.equal(decision?.duration, PACES.normal.hold)
    const words = (story: typeof still) =>
      story.beats.map(({ kind, focus, chapter, caption }) => [kind, focus, chapter, caption])
    assert.deepEqual(words(still), words(moving))
  }
})

void test('AC-9: the story length is the end of its last beat, and nothing is zero long', () => {
  assert.equal(totalOf([]), 0)
  const timeline = timeBeats(
    [
      { kind: 'enter', focus: 'entry', from: 0, to: 1 },
      { kind: 'finish', focus: 'end', from: 1, to: 2 },
    ],
    { pace: PACES.fast, reduced: false },
  )
  assert.equal(totalOf(timeline), 600 + 1800 + 600 + 3600)
})

void test('in real time each beat lasts its real gap, from 400 ms to 30 s, and travels at most half', () => {
  const beats = [
    { kind: 'enter', focus: 'entry', from: 0, to: 1 },
    { kind: 'step', focus: 'a', from: 1, to: 2 },
    { kind: 'step', focus: 'b', from: 2, to: 3 },
    { kind: 'finish', focus: 'end', from: 3, to: 4 },
  ] as const
  const timed = timeBeatsReal(beats, [0, 50, 2000, 90_000], { pace: PACES.normal, reduced: false })
  assert.deepEqual(
    timed.map(({ start, duration }) => [start, duration]),
    [
      [0, 400],
      [400, 1950],
      [2350, 30_000],
      [32_350, 900 + 6000],
    ],
  )
  assert.equal(timed[0]?.travel, 200)
  assert.equal(timeBeatsReal(beats, [], { pace: PACES.normal, reduced: true })[1]?.travel, 0)
})

void test('a story told in real time takes its timing from the events', () => {
  const events = refundEvents()
  const real = buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false, real: true })
  assert.ok(real.beats.every(({ duration }) => duration >= 400 && duration <= 30_000))
})
