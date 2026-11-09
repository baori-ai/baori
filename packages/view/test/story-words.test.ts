import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Beat, BeatKind } from '../src/state/story/beat-kind.js'
import { negate } from '../src/state/story/caption-flow.js'
import { chapterOf } from '../src/state/story/chapters.js'
import { summarise } from '../src/state/story/summary.js'
import {
  cutNear,
  durationWords,
  moneyWords,
  peopleWords,
  personName,
  realDuration,
  roleWords,
} from '../src/state/story/words.js'
import { refundPlan } from './events-support.js'

const beat = (kind: BeatKind, focus = 'x'): Beat => ({ kind, focus, from: 0, to: 1 })

void test('AC-7: a gate keeps the chapter before it and the chapter never goes back', () => {
  const beats = [
    beat('enter'),
    beat('gate'),
    beat('parallel'),
    beat('gate'),
    beat('step', 'type'),
    beat('dive'),
    beat('step', 'mystery'),
  ]
  assert.deepEqual(chapterOf(refundPlan(), beats), [
    'Understand',
    'Understand',
    'Gather',
    'Gather',
    'Gather',
    'Check',
    'Check',
  ])
})

void test('AC-7: an AI step after a decision is Tell and finish is Result', () => {
  const beats = [
    beat('step', 'type'),
    beat('step', 'lookups.order'),
    beat('inner', 'fraud.verdict'),
    beat('decision'),
    beat('step', 'reply'),
    beat('write'),
    beat('finish'),
  ]
  assert.deepEqual(chapterOf(refundPlan(), beats), [
    'Understand',
    'Gather',
    'Check',
    'Decide',
    'Tell',
    'Tell',
    'Result',
  ])
})

void test('AC-8: roles, people and durations read as people say them', () => {
  assert.equal(roleWords('support-lead'), 'the support lead')
  assert.equal(roleWords('finance'), 'finance')
  assert.equal(peopleWords(['support-lead', 'finance']), 'the support lead and finance')
  assert.equal(peopleWords(['a', 'b', 'c']), 'a, b and c')
  assert.equal(peopleWords([]), 'a person')
  assert.equal(personName('sara@acme.example'), 'Sara')
  assert.equal(personName('tom.jones@acme.example'), 'Tom')
  assert.equal(personName(undefined), 'Someone')
  assert.equal(durationWords('2d'), '2 days')
  assert.equal(durationWords('10m'), '10 minutes')
  assert.equal(durationWords('1h'), '1 hour')
  assert.equal(durationWords('soon'), 'soon')
  assert.equal(durationWords(undefined), '')
})

void test('AC-8: money groups en-GB and real durations read in words', () => {
  assert.equal(moneyWords(1250, 'EUR'), '1,250 EUR')
  assert.equal(moneyWords(0.5, undefined), '0.5')
  assert.equal(moneyWords('lots', 'EUR'), 'lots EUR')
  assert.equal(realDuration(9400), '9.4 seconds')
  assert.equal(realDuration(63_000), '63 seconds')
  assert.equal(realDuration(172_800_000), '2 days')
  assert.equal(realDuration(600), '600 ms')
  assert.equal(realDuration(60_000 * 5), '5 minutes')
  assert.equal(realDuration(3_600_000), '1 hour')
  assert.equal(realDuration(undefined), 'an unknown time')
})

void test('AC-8: with no plan words a summary names its fields plainly', () => {
  assert.equal(summarise({ name: 'Nadia', since: '2023-04-02' }), 'Nadia, since 2023')
  assert.equal(summarise({ count: 2 }), 'count 2')
  assert.equal(summarise({ id: 'A7', total: 5 }), 'id A7')
})

void test('AC-8: a long text is cut near the limit at a word boundary with an ellipsis', () => {
  assert.equal(cutNear('short', 10), 'short')
  assert.equal(cutNear('one two three four', 10), 'one two…')
  assert.equal(cutNear('abcdefghijklmnop', 5), 'abcde…')
})

void test('AC-8: summaries read fields by name', () => {
  assert.equal(
    summarise({ name: 'Nadia', since: '2023-04-02' }, { named: 'customer' }),
    'Nadia, customer since 2023',
  )
  assert.equal(summarise({ count: 1 }, { counted: 'recent refunds' }), '1 recent refund')
  assert.equal(summarise({ count: 3 }, { counted: 'recent refunds' }), '3 recent refunds')
  assert.equal(summarise({ ok: true }, { okSaid: 'it looks clean' }), 'it looks clean')
  assert.equal(summarise({ ok: false }, { okSaid: 'it looks clean' }), 'not: it looks clean')
  assert.equal(summarise({ ok: true }), 'ok')
  assert.equal(summarise({ ok: false }), 'not ok')
  assert.equal(summarise({ amount: 120 }, { currency: 'EUR' }), '120 EUR')
  assert.equal(summarise(null), '')
  assert.equal(summarise(4), '4')
  assert.equal(summarise('hi'), '“hi”')
  assert.equal(negate('it looks clean'), 'it does not look clean')
  assert.equal(negate('clean'), 'not: clean')
})
