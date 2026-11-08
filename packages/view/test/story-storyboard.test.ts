import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { buildStory } from '../src/state/story/story.js'
import { PACES, totalOf } from '../src/state/story/timing.js'
import { eventsOf, recorded, refundEvents, refundPlan } from './events-support.js'
import { APPROVED, boardRows, boardTotal, EXPIRED } from './story-support.js'

const TABLES: readonly { readonly heading: string; readonly events: () => Event[] }[] = [
  { heading: APPROVED, events: refundEvents },
  {
    heading: 'Approved as asked (the Approve branch)',
    events: () => recorded('events-approved.jsonl'),
  },
  { heading: 'Declined (the Decline branch)', events: () => recorded('events-declined.jsonl') },
  { heading: EXPIRED, events: () => eventsOf('events-expired.jsonl') },
  { heading: 'A normal refund', events: () => recorded('events-small.jsonl') },
  { heading: 'Over 1,000 needs two people', events: () => recorded('events-four-eyes.jsonl') },
  { heading: 'Fraud is caught', events: () => recorded('events-fraud.jsonl') },
  {
    heading: 'A tool fails, the fallback takes over',
    events: () => recorded('events-fallback.jsonl'),
  },
  { heading: 'An untrusted ticket', events: () => recorded('events-untrusted.jsonl') },
]

for (const { heading, events } of TABLES) {
  void test(`AC-1: the story of "${heading}" is its storyboard table, row by row`, () => {
    const story = buildStory(refundPlan(), events(), { pace: PACES.normal, reduced: false })
    const got = story.beats.map((beat) => ({
      start: (beat.start / 1000).toFixed(1),
      chapter: beat.chapter,
      kind: beat.kind,
      focus: beat.focus,
      caption: beat.caption,
      stamps: beat.stamps.map(({ text }) => text),
    }))
    assert.deepEqual(got, boardRows(heading))
    assert.equal((totalOf(story.beats) / 1000).toFixed(1), boardTotal(heading))
  })
}

void test('AC-1: the storyboard has nine tables, and each one is read', () => {
  assert.equal(TABLES.length, 9)
  for (const { heading } of TABLES) assert.ok(boardRows(heading).length > 10, heading)
})
