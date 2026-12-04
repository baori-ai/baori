import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { devHeaders, stopLeftovers, type Dev } from './cli-harness.js'
import { type ExampleCopy } from './connectors/example-copies.js'
import { calls, named, outputOf } from './connectors/lead-follow-up.js'
import {
  inputOf,
  meeting,
  meetingsCopy,
  meetingsOf,
  personKey,
  playMeetings,
  sent,
  strangerAddress,
  strangerCopy,
  type Meetings,
} from './plays/meeting-follow-up.js'
import type { StreamEvent } from './worker-harness.js'

let copy: ExampleCopy
let dev: Dev
let play: Meetings
let sam = ''

const recorded = /Your answer was recorded/u
const already = /already has its answer/u
const proposedSlot = {
  start: { dateTime: '2026-11-23T09:00:00', timeZone: 'UTC' },
  end: { dateTime: '2026-11-23T10:00:00', timeZone: 'UTC' },
}
const moved = {
  subject: 'Plan review',
  'start.dateTime': '2026-11-24T14:00:00',
  'end.dateTime': '2026-11-24T15:00:00',
}

/** The tools a run called through Outlook, in order, each once per call. */
const tools = (seen: readonly StreamEvent[]): unknown[] =>
  calls(seen).map((call) => (call as unknown[])[0])

/** Each approval.answered of a run, as decision, who and through which channel. */
const answers = (seen: readonly StreamEvent[]): unknown[] =>
  named(seen, 'approval.answered').map(({ value }) => [value?.decision, value?.by, value?.via])

/** What the guard proposed for an approval's write, as approval.requested names it. */
const proposed = (seen: readonly StreamEvent[], index: number): Record<string, unknown> =>
  (named(seen, 'approval.requested')[index]?.value?.proposed ?? {}) as Record<string, unknown>

/** Waits for the run's card number count and gives the card waiting on an answer. */
async function cardOf(url: string, count: number) {
  await play.until(url, count)
  const card = await play.waiting(url)
  assert.ok(card, `card ${String(count)} waits for an answer`)
  return card
}

before(async () => {
  copy = meetingsCopy()
  sam = personKey(copy.root, 'sam')
  dev = await playMeetings(copy.root)
  play = meetingsOf(dev)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  copy.drop()
})

// @obligation AC-1
// @obligation AC-12
void test('AC-1, AC-12: approving both Teams cards sends the email once and makes the event once, and a second or retried press adds nothing', async () => {
  const url = await play.start(sam)
  const email = await cardOf(url, 1)
  const first = await play.until(url, 1)
  assert.deepEqual(tools(first), ['outlook/list-events'])
  assert.equal(sent(first), 0)
  assert.match(await play.press(email, 'approve'), recorded)
  const invite = await cardOf(url, 2)
  assert.match(await play.press(invite, 'approve'), recorded)
  const whole = await play.whole(url)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.deepEqual(tools(whole), [
    'outlook/list-events',
    'outlook/send-message',
    'outlook/create-event',
  ])
  assert.equal(sent(whole), 2)
  const event = outputOf(whole, 'event') as { attendees: { emailAddress: { address: string } }[] }
  assert.deepEqual(
    event.attendees.map((one) => one.emailAddress.address),
    meeting.attendees,
  )
  assert.deepEqual(answers(whole), [
    ['approved', 'jo', 'teams'],
    ['approved', 'jo', 'teams'],
  ])
  assert.deepEqual([play.cards(email.id), play.cards(invite.id)], [['answered'], ['answered']])
  assert.match(await play.press(email, 'approve'), already)
  assert.match(await play.press(invite, 'approve'), already)
  assert.match(await play.press(invite, 'submit', moved), /ran out|already/u)
  const again = await play.whole(url)
  assert.equal(sent(again), 2)
  assert.equal(calls(again).length, 3)
  assert.deepEqual([play.cards(email.id), play.cards(invite.id)], [['answered'], ['answered']])
})

// @obligation AC-2
void test('AC-2: refusing the email card sends nothing, never raises the event card, and the run ends refused by the Teams approver', async () => {
  const url = await play.start(sam)
  const email = await cardOf(url, 1)
  assert.match(await play.press(email, 'refuse'), recorded)
  const whole = await play.whole(url)
  assert.equal(sent(whole), 0)
  assert.deepEqual(tools(whole), ['outlook/list-events'])
  assert.equal(named(whole, 'approval.requested').length, 1)
  assert.deepEqual(answers(whole), [['declined', 'jo', 'teams']])
  assert.equal(whole.at(-1)?.outcome, 'stopped')
  assert.equal((whole.at(-1)?.stoppedBy as { id?: string } | undefined)?.id, 'sendFollowUp')
  assert.equal(whole.at(-2)?.error, 'declined by jo')
  assert.deepEqual(play.cards(email.id), ['answered'])
  assert.match(await play.press(email, 'approve'), already)
  assert.equal(sent(await play.whole(url)), 0)
})

// @obligation AC-3
// @obligation AC-10
void test('AC-3, AC-10: a changed subject and a moved meeting reach Outlook with recipients, time zone and attendees unchanged, after an end before the start is refused on the card', async () => {
  const url = await play.start(sam)
  const email = await cardOf(url, 1)
  const subject = 'Q3 follow-up, 2 actions'
  assert.match(await play.press(email, 'submit', { 'message.subject': subject }), recorded)
  const invite = await cardOf(url, 2)
  const backwards = { ...moved, 'end.dateTime': '2026-11-24T13:00:00' }
  assert.match(await play.press(invite, 'submit', backwards), /The end must be after the start\./u)
  assert.equal((await play.waiting(url))?.id, invite.id)
  assert.equal(sent(await play.until(url, 2)), 1)
  assert.match(await play.press(invite, 'submit', moved), recorded)
  const whole = await play.whole(url)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.equal(sent(whole), 2)
  const asked = proposed(whole, 0).message as Record<string, unknown>
  const mail = inputOf(whole, 'sent').message as Record<string, unknown>
  assert.equal(mail.subject, subject)
  assert.deepEqual(mail.toRecipients, asked.toRecipients)
  assert.deepEqual(mail.body, asked.body)
  const booked = inputOf(whole, 'event')
  assert.deepEqual(proposed(whole, 1).start, proposedSlot.start)
  assert.deepEqual(booked.start, { dateTime: moved['start.dateTime'], timeZone: 'UTC' })
  assert.deepEqual(booked.end, { dateTime: moved['end.dateTime'], timeZone: 'UTC' })
  assert.equal(booked.subject, moved.subject)
  assert.deepEqual(booked.attendees, proposed(whole, 1).attendees)
  const made = outputOf(whole, 'event') as { start: unknown; end: unknown }
  assert.deepEqual([made.start, made.end], [booked.start, booked.end])
  const changes = named(whole, 'approval.answered').map(({ value }) => value?.change)
  assert.deepEqual(changes, [{ 'message.subject': subject }, moved])
})

// @obligation AC-13
void test('AC-13: an approved email goes once even when the invite is refused, no event is made, and the run ends refused naming who refused', async () => {
  const url = await play.start(sam)
  assert.match(await play.press(await cardOf(url, 1), 'approve'), recorded)
  const invite = await cardOf(url, 2)
  assert.match(await play.press(invite, 'refuse'), recorded)
  const whole = await play.whole(url)
  assert.equal(sent(whole), 1)
  assert.deepEqual(tools(whole), ['outlook/list-events', 'outlook/send-message'])
  assert.equal(outputOf(whole, 'event'), undefined)
  assert.deepEqual(answers(whole), [
    ['approved', 'jo', 'teams'],
    ['declined', 'jo', 'teams'],
  ])
  assert.equal(whole.at(-1)?.outcome, 'stopped')
  assert.equal((whole.at(-1)?.stoppedBy as { id?: string } | undefined)?.id, 'bookMeeting')
  assert.equal(whole.at(-2)?.error, 'declined by jo')
})

// @obligation AC-15
void test('AC-15: a run with no person on its key fails at the first Outlook call, naming the missing person, with no card raised', async () => {
  const url = await play.start(devHeaders.authorization?.replace(/^Bearer /u, '') ?? '')
  const whole = await play.whole(url)
  assert.equal(whole.at(-1)?.type, 'RUN_ERROR')
  assert.equal(whole.at(-1)?.code, 'tool_failed')
  const failed = whole.find((event) => event.type === 'STEP_FINISHED' && event.status === 'failed')
  assert.ok(failed, 'a step failed')
  assert.equal(failed.stepName, 'events')
  assert.match(String(failed.error), /connection outlook needs a person to sign in/u)
  assert.match(String(failed.error), /run it as a signed-in person/u)
  assert.equal(named(whole, 'approval.requested').length, 0)
  assert.equal(sent(whole), 0)
})

// @obligation AC-14
// @obligation AC-18
void test('AC-14: a draft addressed to someone who did not attend stops the run with a plain reason before any card, and nothing is sent', async () => {
  const strange = strangerCopy()
  const key = personKey(strange.root, 'sam')
  const other = await playMeetings(strange.root)
  try {
    const run = meetingsOf(other)
    const url = await run.start(key)
    const whole = await run.whole(url)
    const asked = outputOf(whole, 'draft') as { message: { toRecipients: unknown[] } }
    assert.deepEqual(asked.message.toRecipients.at(-1), {
      emailAddress: { address: strangerAddress },
    })
    assert.equal(whole.at(-1)?.outcome, 'stopped')
    const gate = 'unlessDraftMessageToRecipientsInputAttendees'
    assert.equal((whole.at(-1)?.stoppedBy as { id?: string } | undefined)?.id, gate)
    assert.match(
      JSON.stringify(named(whole, 'gate.stopped').map(({ value }) => value?.action)),
      /did not attend the meeting, so no approval was asked and nothing was sent/u,
    )
    assert.equal(named(whole, 'approval.requested').length, 0)
    assert.equal(await run.waiting(url), undefined)
    assert.deepEqual(tools(whole), ['outlook/list-events'])
    assert.equal(sent(whole), 0)
  } finally {
    process.kill(-(other.child.pid ?? 0), 'SIGINT')
    await other.ended
    strange.drop()
  }
})
