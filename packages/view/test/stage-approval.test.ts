import assert from 'node:assert/strict'
import { test } from 'node:test'

import { answererOf, stampWords } from '../src/state/story/stamps/answerer.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan } from './events-support.js'

const beatsOf = (name: string) =>
  buildStory(refundPlan(), name === 'main' ? refundEvents() : eventsOf(name), {
    pace: PACES.normal,
    reduced: false,
  }).beats

void test('AC-2: the recorded answerer of a decision is named from the answer that follows', () => {
  const beats = beatsOf('main')
  const decision = beats.findIndex(({ kind }) => kind === 'decision')
  assert.equal(answererOf(beats, decision), 'Sara')
  assert.equal(answererOf(beats, 0), undefined)
  const expired = beatsOf('events-expired.jsonl')
  assert.equal(
    answererOf(
      expired,
      expired.findIndex(({ kind }) => kind === 'decision'),
    ),
    undefined,
  )
})

void test('a declined answer names who declined', () => {
  const beats = [
    { kind: 'decision', focus: 'a', stamps: [] },
    { kind: 'answer', focus: 'a', stamps: [{ text: 'declined by Omar' }] },
  ]
  assert.equal(answererOf(beats, 0), 'Omar')
})

void test('AC-3: a stamp shows its decision large and the rest under it', () => {
  assert.deepEqual(stampWords('approved · 120 EUR · Sara'), {
    head: 'Approved',
    rest: '120 EUR · Sara',
  })
  assert.deepEqual(stampWords('approved · Sara'), { head: 'Approved', rest: 'Sara' })
  assert.deepEqual(stampWords('declined by Sara'), { head: 'Declined', rest: 'Sara' })
  assert.deepEqual(stampWords('no answer in time'), { head: 'No answer in time', rest: '' })
})
