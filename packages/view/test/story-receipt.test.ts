import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { costWords, toldWords, waitedFor } from '../src/state/story/receipt/receipt-rows.js'
import { ticketName } from '../src/state/story/receipt/receipt.js'
import { buildStory } from '../src/state/story/story.js'
import { PACES } from '../src/state/story/timing.js'
import { eventsOf, refundEvents, refundPlan } from './events-support.js'
import { begin, end, finished, started } from './story-support.js'

const storyOf = (events: readonly Event[]) =>
  buildStory(refundPlan(), events, { pace: PACES.normal, reduced: false })

const rowsOf = (events: readonly Event[]): Readonly<Record<string, string>> =>
  Object.fromEntries(storyOf(events).receipt.rows.map(({ label, text }) => [label, text]))

void test('AC-1: the approved run says what changed, who decided, the reply, who was told, the cost and the time', () => {
  const story = storyOf(refundEvents())
  assert.equal(story.receipt.headline, 'Refunded 120 EUR')
  const rows = rowsOf(refundEvents())
  assert.equal(rows['What changed'], 'refunded 120 EUR, reference re_8Qz')
  assert.equal(rows['Who decided'], 'approved · 120 EUR · Sara')
  assert.match(rows.Reply ?? '', /^“Hi Nadia, we are sorry/)
  assert.match(rows['Who was told'] ?? '', /^#support: “Refunded 120 EUR on order 1042”$/)
  assert.equal(rows.Cost, '0.0035 EUR of a 0.05 EUR budget')
  assert.equal(rows['Real time'], '63 seconds, of which 60 seconds waiting for a person')
  assert.equal(story.ticket, 'Ticket 4812 · Refund for order 1042')
})

void test('AC-2: a run nobody answered changed nothing and waited its two days', () => {
  const events = eventsOf('events-expired.jsonl')
  assert.equal(storyOf(events).receipt.headline, 'Nothing changed')
  const rows = rowsOf(events)
  assert.equal(rows['What changed'], 'Nothing. No money moved.')
  assert.equal(rows['Who decided'], undefined)
  assert.equal(rows['Real time'], '2 days, of which 2 days waiting for a person')
})

void test('AC-3: a run with no person, no cost and no write says so plainly', () => {
  const events = [
    started(),
    begin(2, 'type', 'ai'),
    end(3, 'type', { output: 'refund' }),
    finished(4, { outcome: 'completed', durationMs: 900 }),
  ]
  const rows = rowsOf(events)
  assert.equal(rows['Who decided'], 'No person was needed')
  assert.equal(rows.Cost, 'No cost recorded')
  assert.equal(rows['Real time'], '900 ms')
  assert.equal(rows['What changed'], undefined)
})

void test('the ticket is named from its id and subject, or plainly when the input has neither', () => {
  assert.equal(ticketName({ id: '7' }, 'ticket'), 'Ticket 7')
  assert.equal(ticketName({ subject: 'Hello' }, 'ticket'), 'The ticket · Hello')
  assert.equal(ticketName(undefined, 'ticket'), 'The ticket')
})

void test('AC-39: the receipt rows fall back to plain words when the events say little', () => {
  const told = (value: object): Event => ({
    type: 'CUSTOM',
    timestamp: 0,
    runId: 'run-1',
    name: 'notify.sent',
    value: { step: { kind: 'notify' }, ...value },
  })
  assert.deepEqual(
    toldWords([told({ channel: '#ops' }), told({}), told({ to: 'a', preview: 'Hi' })]),
    ['#ops', 'the channel', 'a: “Hi”'],
  )
  assert.equal(costWords({ money: { amount: 2 } }, undefined), '2')
  const asked = { type: 'CUSTOM', name: 'approval.requested', timestamp: 5 }
  const events = [{ ...asked, value: { approvalId: 'a' } }, { type: 'RUN_FINISHED' }] as Event[]
  assert.equal(waitedFor(events), -5)
})
