import assert from 'node:assert/strict'
import { test } from 'node:test'

import { reduceView } from '../src/state/reduce-view.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { retimeAt } from '../src/state/story/player/retime.js'
import { chapterSegments, clockWords, decisionAt } from '../src/state/story/player/segments.js'
import {
  DEFAULT_SETTINGS,
  readSettings,
  SETTINGS_KEY,
  writeSettings,
} from '../src/state/story/player/settings.js'
import { speedWords } from '../src/state/story/player/speed-words.js'
import { seekTo, startClock, timeAt, toggle } from '../src/state/story/story-clock.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { refundEvents, refundPlan } from './events-support.js'

const story = (real = false) =>
  buildStory(refundPlan(), refundEvents(), { pace: PACES.normal, reduced: false, real })

void test('AC-1: the chapter segments follow the chapters, meet end to start and end with the story', () => {
  const { beats } = story()
  const segments = chapterSegments(beats)
  assert.deepEqual(
    segments.map(({ chapter }) => chapter),
    ['Title', 'Understand', 'Gather', 'Check', 'Decide', 'Act', 'Tell', 'Result', 'Credits'],
  )
  segments.forEach((segment, at) => {
    assert.notEqual(segment.chapter, segments[at + 1]?.chapter)
    const next = segments[at + 1]
    if (next !== undefined) assert.equal(segment.end, next.start)
    assert.equal(beats[segment.first]?.chapter, segment.chapter)
  })
  assert.equal(segments.at(-1)?.end, totalOf(beats))
  assert.deepEqual(chapterSegments([]), [])
})

void test('AC-2: the decision is the first beat where a person decides, or -1', () => {
  const { beats } = story()
  const at = decisionAt(beats)
  assert.equal(beats[at]?.kind, 'decision')
  assert.ok(beats.slice(0, at).every(({ kind }) => kind !== 'decision'))
  assert.equal(decisionAt(beats.filter(({ kind }) => kind !== 'decision')), -1)
})

void test('AC-3: story time reads as minutes and seconds, to the nearest second, never below zero', () => {
  assert.deepEqual([0, 499, 500, 61_000, -5].map(clockWords), [
    '0:00',
    '0:00',
    '0:01',
    '1:01',
    '0:00',
  ])
})

void test('AC-4: a time carried to the other timing keeps the beat and its share, and past the end ends', () => {
  const told = story().beats
  const real = story(true).beats
  const beat = told[5]
  const there = real[5]
  assert.ok(beat !== undefined && there !== undefined)
  const middle = beat.start + beat.duration / 2
  assert.equal(retimeAt(told, real, middle), there.start + there.duration / 2)
  assert.equal(retimeAt(told, real, totalOf(told) + 10), totalOf(real))
})

void test('AC-4: a beat with no length carries its start, and beats the other timing lacks keep t', () => {
  const still = [
    { start: 0, travel: 0, duration: 0 },
    { start: 0, travel: 0, duration: 100 },
  ]
  assert.equal(retimeAt(still, still, 0), 0)
  const long = [
    { start: 0, travel: 0, duration: 100 },
    { start: 100, travel: 0, duration: 100 },
  ]
  const short = [{ start: 0, travel: 0, duration: 300 }]
  assert.equal(retimeAt(long, short, 150), 150)
  const gap = [
    { start: 0, travel: 0, duration: 0 },
    { start: 50, travel: 0, duration: 100 },
  ]
  assert.equal(retimeAt(gap, long, 10), 0)
})

void test('AC-5: the remembered settings fall back for anything missing or out of range', () => {
  for (const raw of [null, '{}', '{oops', '{"speed":3}', '"text"', 'null']) {
    assert.deepEqual(readSettings(raw), DEFAULT_SETTINGS, String(raw))
  }
  assert.deepEqual(readSettings('{"speed":2,"real":true}'), { speed: 2, real: true })
  assert.deepEqual(readSettings('{"speed":0.5,"real":"yes"}'), { speed: 0.5, real: false })
  const held = { speed: 0.5, real: true } as const
  assert.deepEqual(readSettings(writeSettings(held)), held)
  assert.equal(SETTINGS_KEY, 'baori.view.player')
})

void test('AC-6: seeking keeps t inside the story and play inside it, and stops at the end', () => {
  const playing = startClock(1000, 0)
  const paused = toggle(playing, 0)
  assert.equal(timeAt(seekTo(playing, -10, 5), 5), 0)
  assert.equal(seekTo(playing, 500, 5).playing, true)
  assert.equal(timeAt(seekTo(playing, 500, 5), 105), 600)
  assert.equal(seekTo(paused, 500, 5).playing, false)
  const ended = seekTo(playing, 5000, 5)
  assert.equal(ended.at, 1000)
  assert.equal(ended.playing, false)
})

void test('AC-7: a rewind rebuilds the run from the events given and leaves the rest of the view', () => {
  const events = refundEvents()
  const start: ViewState = { ...emptyView, runId: 'run_1', replay: true }
  const full = events.reduce<ViewState>(
    (state, event) => reduceView(state, { type: 'event', event }),
    start,
  )
  const back = reduceView(full, { type: 'rewind', events: events.slice(0, 3) })
  assert.deepEqual(back.run, reduceAll(events.slice(0, 3)))
  assert.deepEqual({ ...back, run: full.run }, full)
})

void test('FR-13: the pill names the speed, story or real, with the real run’s time', () => {
  assert.equal(
    speedWords({ real: false, speed: 1, took: 63_000 }),
    'Played at story speed · the real run took 63 seconds',
  )
  assert.equal(
    speedWords({ real: false, speed: 0.5, took: 63_000 }),
    'Played at half story speed · the real run took 63 seconds',
  )
  assert.equal(
    speedWords({ real: false, speed: 2, took: undefined }),
    'Played at double story speed · the real run took an unknown time',
  )
  assert.equal(speedWords({ real: true, speed: 1 }), 'Played in real time')
  assert.equal(speedWords({ real: true, speed: 2 }), 'Played at double real time')
  assert.equal(speedWords({ real: true, speed: 0.5 }), 'Played at half real time')
})
