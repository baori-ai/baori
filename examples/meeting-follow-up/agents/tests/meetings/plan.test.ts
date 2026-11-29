import assert from 'node:assert/strict'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { compileAgent } from 'baori'

import { freeSlot, weekAfter } from '../../app/meetings/slots/free-slot.js'
import { PickSlot } from '../../app/meetings/steps/PickSlot.js'

const root = fileURLToPath(new URL('../..', import.meta.url))

const plan = await compileAgent({ root, agent: 'meeting-follow-up' })
const stepOf = (id: string): Record<string, unknown> =>
  plan.steps.find((step) => step.id === id) as unknown as Record<string, unknown>

/** An event as the Microsoft 365 fake calendar writes it. */
const event = (start: string, end: string, extra: object = {}): object => ({
  id: `e-${start}`,
  subject: 'Busy',
  start: { dateTime: start, timeZone: 'UTC' },
  end: { dateTime: end, timeZone: 'UTC' },
  isCancelled: false,
  attendees: [],
  ...extra,
})

const slot = (events: readonly object[], heldOn = '2026-11-12'): string | undefined =>
  freeSlot({ value: events }, heldOn)?.start.dateTime

// @obligation AC-6
void test('AC-6: the plan raises the email card before the event card, each bound to its write', () => {
  assert.deepEqual(
    plan.steps.map((step) => `${step.kind}:${step.id}`),
    [
      'tool:events',
      'code:slot',
      'gate:unlessSlotFound',
      'ai:draft',
      'gate:unlessDraftMessageToRecipientsInputAttendees',
      'approval:sendFollowUp',
      'tool:sent',
      'approval:bookMeeting',
      'tool:event',
    ],
  )
  assert.equal(stepOf('sendFollowUp').binds, 'sent')
  assert.equal(stepOf('bookMeeting').binds, 'event')
})

// @obligation AC-6
void test('AC-6: the email approval may change only the subject, as text, in a Teams card', () => {
  const approval = stepOf('sendFollowUp')
  assert.deepEqual(approval.canChange, ['message.subject'])
  assert.deepEqual(approval.changeKinds, { 'message.subject': 'text' })
  assert.deepEqual(Object.keys(approval.via as object), ['teams'])
})

// @obligation AC-6
void test('AC-6: the event approval may change the subject and the pair of times, nothing else', () => {
  const approval = stepOf('bookMeeting')
  assert.deepEqual(approval.canChange, ['subject', 'start.dateTime', 'end.dateTime'])
  assert.deepEqual(approval.changeKinds, {
    subject: 'text',
    'start.dateTime': 'start',
    'end.dateTime': 'end',
  })
  assert.deepEqual(Object.keys(approval.via as object), ['teams'])
})

// @obligation AC-14
void test('AC-14: the attendee check stops the run before the email card is raised', () => {
  const ids = plan.steps.map((step) => step.id)
  const gate = stepOf('unlessDraftMessageToRecipientsInputAttendees')
  assert.ok(ids.indexOf(gate.id as string) < ids.indexOf('sendFollowUp'))
  assert.deepEqual((gate.condition as { reads: string[] }).reads, [
    'draft.message.toRecipients',
    'input.attendees',
  ])
  assert.equal((gate.otherwise as { action: string }).action, 'stop')
})

// @obligation AC-6
void test('AC-6: a week with no free hour stops at a named gate before any card', () => {
  const ids = plan.steps.map((step) => step.id)
  assert.ok(ids.indexOf('unlessSlotFound') < ids.indexOf('sendFollowUp'))
  assert.match((stepOf('unlessSlotFound').otherwise as { reason: string }).reason, /no free hour/u)
})

// @obligation AC-6
void test('AC-6: the search covers Monday to Friday of the week after the meeting', () => {
  assert.deepEqual(weekAfter('2026-11-12'), {
    startDateTime: '2026-11-16T00:00:00',
    endDateTime: '2026-11-21T00:00:00',
  })
  assert.equal(weekAfter('2026-11-16').startDateTime, '2026-11-23T00:00:00')
  assert.equal(weekAfter('2026-11-15').startDateTime, '2026-11-16T00:00:00')
  assert.equal(weekAfter('2026-11-14').startDateTime, '2026-11-16T00:00:00')
})

// @obligation AC-6
void test('AC-6: free-slot picks 09:00 Monday of the next week on an empty calendar', () => {
  assert.equal(slot([]), '2026-11-16T09:00:00')
  assert.deepEqual(freeSlot({ value: [] }, '2026-11-12')?.end, {
    dateTime: '2026-11-16T10:00:00',
    timeZone: 'UTC',
  })
})

// @obligation AC-6
void test('AC-6: free-slot skips busy hours, a half-hour overlap, and cancelled events', () => {
  const seeded = [
    event('2026-11-16T09:00:00', '2026-11-16T10:00:00'),
    event('2026-11-16T10:30:00.0000000', '2026-11-16T11:30:00.0000000'),
    event('2026-11-16T12:00:00', '2026-11-16T13:00:00', { isCancelled: true }),
  ]
  assert.equal(slot(seeded.slice(0, 1)), '2026-11-16T10:00:00')
  assert.equal(slot(seeded.slice(0, 2)), '2026-11-16T12:00:00')
  assert.equal(slot(seeded.slice(2)), '2026-11-16T09:00:00')
})

// @obligation AC-6
void test('AC-6: free-slot moves to the next day when a day is full', () => {
  const monday = event('2026-11-16T09:00:00', '2026-11-16T17:00:00')
  assert.equal(slot([monday]), '2026-11-17T09:00:00')
  const friday = event('2026-11-20T09:00:00', '2026-11-20T16:00:00')
  const week = ['16', '17', '18', '19'].map((d) =>
    event(`2026-11-${d}T09:00:00`, `2026-11-${d}T17:00:00`),
  )
  assert.equal(slot([...week, friday]), '2026-11-20T16:00:00')
})

// @obligation AC-6
void test('AC-6: free-slot returns none for a full week', () => {
  const week = ['16', '17', '18', '19', '20'].map((d) =>
    event(`2026-11-${d}T08:00:00`, `2026-11-${d}T18:00:00`),
  )
  assert.equal(freeSlot({ value: week }, '2026-11-12'), undefined)
})

// @obligation AC-6
void test('AC-6: the slot step says found with the hour, and not found for a full week', () => {
  const step = new PickSlot()
  assert.equal(step.run({ events: { value: [] }, heldOn: '2026-11-12' }).found, true)
  const week = ['16', '17', '18', '19', '20'].map((d) =>
    event(`2026-11-${d}T08:00:00`, `2026-11-${d}T18:00:00`),
  )
  const none = step.run({ events: { value: week }, heldOn: '2026-11-12' })
  assert.equal(none.found, false)
  assert.equal(none.start.dateTime, '')
})
