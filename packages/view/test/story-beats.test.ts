import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildBeats } from '../src/state/story/beats.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan, stepRef } from './events-support.js'
import {
  again,
  APPROVED,
  begin,
  boardRows,
  custom,
  end,
  EXPIRED,
  started,
} from './story-support.js'

const normal = { pace: PACES.normal, reduced: false }

const recordings = [
  { heading: APPROVED, events: refundEvents() },
  { heading: EXPIRED, events: eventsOf('events-expired.jsonl') },
] as const

const shapeOf = (heading: string, events: Parameters<typeof buildStory>[1]) => {
  const story = buildStory(refundPlan(), events, normal)
  const got = story.beats.map(({ kind, focus, chapter, caption }) => ({
    kind,
    focus,
    chapter,
    caption,
  }))
  const want = boardRows(heading).map(({ kind, focus, chapter, caption }) => ({
    kind,
    focus,
    chapter,
    caption,
  }))
  return { got, want }
}

void test('AC-1: AC-13: the refund recording gives the 19 beats, focus, chapters and captions of the storyboard', () => {
  const { got, want } = shapeOf(APPROVED, refundEvents())
  assert.equal(want.length, 19)
  assert.equal(got[0]?.kind, 'title')
  assert.equal(got.at(-1)?.kind, 'credits')
  assert.deepEqual(got, want)
})

void test('AC-2: AC-14: the time-runs-out recording gives the 14 beats, focus, chapters and captions of the storyboard', () => {
  const { got, want } = shapeOf(EXPIRED, eventsOf('events-expired.jsonl'))
  assert.equal(want.length, 14)
  assert.deepEqual(got, want)
})

const tiles = (beats: readonly { readonly from: number; readonly to: number }[], count: number) => {
  assert.equal(beats[0]?.from, 0)
  beats.forEach((beat, at) => {
    assert.ok(beat.from < beat.to, `beat ${String(at)} is empty`)
    assert.equal(beat.to, beats[at + 1]?.from ?? count)
  })
}

void test('AC-4: every event belongs to exactly one beat and the ranges tile the run', () => {
  for (const { events } of recordings) tiles(buildBeats(refundPlan(), events), events.length)
  const alone = buildBeats(refundPlan(), [started()])
  assert.deepEqual(alone, [{ kind: 'enter', focus: 'entry', from: 0, to: 1 }])
  const single = buildBeats(refundPlan(), [begin(4, 'type', 'ai')])
  tiles(single, 1)
  assert.equal(single.length, 1)
  assert.deepEqual(buildBeats(refundPlan(), []), [])
})

void test('AC-4: events out of seq order are tiled in seq order', () => {
  const events = refundEvents()
  const shuffled = [...events].reverse()
  assert.deepEqual(buildBeats(refundPlan(), shuffled), buildBeats(refundPlan(), events))
})

void test('AC-6: tool calls, data flow, cost, notify and write events never open a beat', () => {
  const quiet = [
    { type: 'TOOL_CALL_START', toolCallId: 'refund#1', toolCallName: 'x', step: stepRef('refund') },
    { type: 'TOOL_CALL_ARGS', toolCallId: 'refund#1', delta: '{}' },
    { type: 'TOOL_CALL_END', toolCallId: 'refund#1' },
    { type: 'TOOL_CALL_RESULT', toolCallId: 'refund#1', messageId: 'm', content: '{}' },
  ]
  const events = [
    started(),
    begin(2, 'refund'),
    ...quiet.map((fields, at) => ({ ...fields, seq: 3 + at, timestamp: 1, runId: 'r' }) as never),
    custom(7, 'data.flow', { to: stepRef('refund') }),
    custom(8, 'cost.updated', { step: stepRef('refund'), runTotal: {} }),
    custom(9, 'notify.sent', { step: stepRef('refund'), channel: 'slack' }),
    custom(10, 'write.sent', { step: stepRef('refund'), outcome: 'sent' }),
    end(11, 'refund'),
  ]
  assert.deepEqual(
    buildBeats(refundPlan(), events).map(({ kind, from, to }) => [kind, from, to]),
    [
      ['enter', 0, 1],
      ['write', 1, 11],
    ],
  )
})

void test('AC-6: a restarted step and a fallback path stay in their beat, the next top-level step opens one', () => {
  const events = [
    started(),
    begin(2, 'refund'),
    end(3, 'refund', { status: 'failed', error: 'down' }),
    again(4, 'refund', 'tool'),
    custom(5, 'fallback.used', {
      step: stepRef('refund'),
      fallback: stepRef('refund.manualRefund'),
      error: 'down',
    }),
    begin(6, 'refund.manualRefund'),
    end(7, 'refund.manualRefund'),
    begin(8, 'reply', 'ai'),
  ]
  assert.deepEqual(
    buildBeats(refundPlan(), events).map(({ kind, focus, from }) => [kind, focus, from]),
    [
      ['enter', 'entry', 0],
      ['write', 'refund', 1],
      ['fallback', 'refund', 4],
      ['step', 'reply', 7],
    ],
  )
})

void test('AC-6: parallel branches stay in their group beat', () => {
  const events = [
    started(),
    begin(2, 'lookups', 'parallel'),
    begin(3, 'lookups.order'),
    begin(4, 'lookups.customer'),
  ]
  assert.deepEqual(
    buildBeats(refundPlan(), events).map(({ kind, to }) => [kind, to]),
    [
      ['enter', 1],
      ['parallel', 4],
    ],
  )
})
