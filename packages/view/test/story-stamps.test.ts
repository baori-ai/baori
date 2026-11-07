import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event, Step } from '@baori/contract'

import {
  aiStamps,
  branchWord,
  fallbackWord,
  past,
  verdictWord,
  writeWord,
} from '../src/state/story/stamps/stamp-words.js'
import { reduceAll } from '../src/state/reduce-run.js'
import { stampsOf } from '../src/state/story/stamps/stamps.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan, stepRef } from './events-support.js'
import {
  APPROVED,
  begin,
  boardRows,
  custom,
  end,
  EXPIRED,
  planOf,
  started,
} from './story-support.js'

const plan = refundPlan()
const options = { pace: PACES.normal, reduced: false }
const texts = (events: readonly Event[]): readonly (readonly string[])[] =>
  buildStory(plan, events, options).beats.map(({ stamps }) => stamps.map(({ text }) => text))

const stampsAt = (events: readonly Event[], kind: string): readonly string[] =>
  buildStory(plan, events, options)
    .beats.find((beat) => beat.kind === kind)
    ?.stamps.map(({ text }) => text) ?? ['no beat']

for (const { heading, events } of [
  { heading: APPROVED, events: refundEvents() },
  { heading: EXPIRED, events: eventsOf('events-expired.jsonl') },
]) {
  void test(`AC-1: each beat's stamps equal the storyboard's Stamps column: ${heading}`, () => {
    assert.deepEqual(
      texts(events),
      boardRows(heading).map(({ stamps }) => stamps),
    )
  })
}

void test('AC-2: an untrusted AI answer adds the untrusted text stamp', () => {
  const events = [
    started(),
    begin(2, 'type', 'ai'),
    end(3, 'type', { output: 'refund', untrusted: true }),
  ]
  assert.deepEqual(stampsAt(events, 'step'), ['refund', 'untrusted text'])
})

void test('AC-2: a gate that stops hands the ticket on, and one that passes stamps nothing', () => {
  const gate = (status: string): Event[] => [
    started(),
    begin(2, 'unlessFraudOk', 'gate'),
    end(3, 'unlessFraudOk', { status }),
  ]
  assert.deepEqual(stampsAt(gate('stopped'), 'gate'), ['to fraud team'])
  assert.deepEqual(stampsAt(gate('done'), 'gate'), [])
})

const answered = (fields: object): Event[] => [
  started(),
  begin(2, 'largeRefund', 'approval'),
  custom(3, 'approval.requested', { approvalId: 'a', step: stepRef('largeRefund', 'approval') }),
  custom(4, 'approval.answered', { approvalId: 'a', by: 'sara@acme.example', ...fields }),
]

void test('AC-2: an answer stamps who decided, and a changed amount with it', () => {
  assert.deepEqual(stampsAt(answered({ decision: 'declined' }), 'answer'), ['declined by Sara'])
  assert.deepEqual(stampsAt(answered({ decision: 'approved' }), 'answer'), ['approved · Sara'])
  const changed = answered({ decision: 'approved', change: { amount: 120 } })
  assert.deepEqual(stampsAt(changed, 'answer'), ['approved · 120 · Sara'])
})

void test('AC-2: a failed write stamps nothing and its fallback says what was queued', () => {
  const events = [
    started(),
    begin(2, 'refund'),
    end(3, 'refund', { status: 'failed', error: 'down' }),
    custom(4, 'fallback.used', {
      step: stepRef('refund'),
      fallback: stepRef('refund.manualRefund'),
    }),
  ]
  assert.deepEqual(stampsAt(events, 'write'), [])
  assert.deepEqual(stampsAt(events, 'fallback'), ['manual refund queued'])
})

void test('a sub-agent that does not look clean stamps the risk its name is about', () => {
  const events = [
    started(),
    begin(2, 'fraud', 'agent'),
    custom(3, 'agent.finished', { step: stepRef('fraud', 'agent') }),
    end(4, 'fraud', { output: { ok: false } }),
  ]
  const story = buildStory(plan, events, options)
  assert.deepEqual(
    story.beats.flatMap(({ stamps }) => stamps.map(({ text }) => text)),
    ['fraud risk'],
  )
})

void test('a notify with nowhere named stamps nothing, and a write with no amount says its verb', () => {
  const events = [started(), begin(2, 'refundIssued', 'notify'), end(3, 'refundIssued')]
  assert.deepEqual(stampsAt(events, 'notify'), [])
  assert.equal(writeWord(undefined, {}), 'changed')
  assert.equal(past('queue'), 'queued')
  assert.equal(past('refund'), 'refunded')
})

void test('the stamp words read money, names and verdicts from any shape they are given', () => {
  assert.deepEqual(aiStamps(undefined), [])
  assert.equal(branchWord(undefined, 'EUR'), undefined)
  assert.equal(branchWord({ amount: 5 }, 'EUR'), '5 EUR')
  assert.equal(branchWord({ total: 1250, currency: 'USD' }, 'EUR'), '1,250 USD')
  assert.equal(branchWord({ name: 'Nadia' }, 'EUR'), 'Nadia')
  assert.deepEqual(verdictWord(undefined, true), { text: 'ok', tone: 'water' })
  assert.deepEqual(verdictWord(undefined, false), { text: 'agent risk', tone: 'danger' })
  assert.equal(verdictWord({ id: 'audit', kind: 'code' }, false).text, 'audit risk')
  assert.equal(
    writeWord({ id: 'w', kind: 'tool', tool: 'issue-refund' } as Step, { amount: 3 }, 'EUR'),
    'refunded 3 EUR',
  )
  assert.equal(
    writeWord({ id: 'w', kind: 'tool', tool: 'send' } as Step, { amount: 3, currency: 'USD' }),
    'sended 3 USD',
  )
  assert.equal(fallbackWord(undefined), 'fallback used')
  assert.equal(
    fallbackWord({ id: 'f', kind: 'code', title: 'Queue a manual refund' }),
    'manual refund queued',
  )
})

void test('a notify names its channel when no address is given, and an empty branch stamps nothing', () => {
  const told = [
    started(),
    begin(2, 'refundIssued', 'notify'),
    custom(3, 'notify.sent', { channel: 'slack' }),
  ]
  assert.deepEqual(stampsAt(told, 'notify'), ['slack told'])
  const bare = [
    started(),
    begin(2, 'lookups', 'parallel'),
    begin(3, 'lookups.order'),
    end(4, 'lookups.order', { output: { status: 'delivered' } }),
  ]
  assert.deepEqual(stampsAt(bare, 'parallel'), [])
})

void test("a fallback with no path named stamps the step's own fallback, and a bare gate stops quietly", () => {
  const events = [
    started(),
    begin(2, 'refund'),
    end(3, 'refund', { status: 'failed' }),
    custom(4, 'fallback.used', { step: stepRef('refund') }),
  ]
  assert.deepEqual(stampsAt(events, 'fallback'), ['manual refund queued'])
  const gatePlan = planOf({ id: 'g', kind: 'gate', title: 'Go on' })
  const gate = [started(), begin(2, 'g', 'gate'), end(3, 'g', { status: 'stopped' })]
  const stamps = buildStory(gatePlan, gate, options).beats.flatMap(({ stamps: held }) => held)
  assert.deepEqual(stamps, [])
})

void test('a beat on a step the plan does not hold stamps nothing, and a bare write says its verb', () => {
  const context = { plan, events: [], run: reduceAll([]) }
  for (const kind of ['step', 'parallel'] as const) {
    assert.deepEqual(stampsOf(context, { kind, focus: 'nowhere', from: 0, to: 0 }), [])
  }
  assert.equal(writeWord({ id: 'publish', kind: 'code' }, undefined), 'published')
})
