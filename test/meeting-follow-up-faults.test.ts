import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { stopLeftovers, type Dev } from './cli-harness.js'
import { type ExampleCopy } from './connectors/example-copies.js'
import { named } from './connectors/lead-follow-up.js'
import {
  inputOf,
  meetingsCopy,
  meetingsOf,
  meetingWith,
  personKey,
  playMeetings,
  sent,
  strangerInTeams,
  type Meetings,
} from './plays/meeting-follow-up.js'
import type { StreamEvent } from './worker-harness.js'

let copy: ExampleCopy
let dev: Dev
let play: Meetings
let sam = ''

const recorded = /Your answer was recorded/u

/** Waits for the run's card number count and gives the card waiting on an answer. */
async function cardOf(url: string, count: number) {
  await play.until(url, count)
  const card = await play.waiting(url)
  assert.ok(card, `card ${String(count)} waits for an answer`)
  return card
}

/** The recipient addresses of the email a run sent. */
const sentTo = (seen: readonly StreamEvent[]): unknown[] =>
  (
    inputOf(seen, 'sent').message as { toRecipients: { emailAddress: { address: string } }[] }
  ).toRecipients.map((one) => one.emailAddress.address)

/** The body text of the email a run sent. */
const bodyOf = (seen: readonly StreamEvent[]): string =>
  JSON.stringify((inputOf(seen, 'sent').message as { body: unknown }).body)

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

// @obligation AC-16
void test('AC-16, F4: a change to the recipients is refused on the card, the approval stays pending, and the later approve sends once to the attendees only', async () => {
  const url = await play.start(sam)
  const email = await cardOf(url, 1)
  const change = { 'message.toRecipients': 'mallory@example.net' }
  assert.match(
    await play.press(email, 'submit', change),
    /Message\.toRecipients: This field cannot be changed here\./u,
  )
  const waiting = await play.waiting(url)
  assert.equal(waiting?.id, email.id)
  const seen = await play.until(url, 1)
  assert.equal(sent(seen), 0)
  assert.equal(named(seen, 'approval.answered').length, 0)
  assert.match(await play.press(email, 'approve'), recorded)
  const invite = await cardOf(url, 2)
  assert.match(await play.press(invite, 'approve'), recorded)
  const whole = await play.whole(url)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  const refused = named(whole, 'approval.answer_refused')
  assert.equal(refused.length, 1)
  assert.equal(refused[0]?.value?.reason, 'change-refused')
  assert.equal(named(whole, 'write.sent').length, 2)
  const asked = named(whole, 'approval.requested')[0]?.value?.proposed as {
    message: { toRecipients: { emailAddress: { address: string } }[] }
  }
  assert.deepEqual(
    sentTo(whole),
    asked.message.toRecipients.map((one) => one.emailAddress.address),
  )
  assert.deepEqual(sentTo(whole), ['ana@example.com', 'ben@example.com'])
})

// @obligation AC-17
void test('AC-17, F5: a Teams user who is not an approver is told so in their own reply, nothing is recorded, and the later approve by jo sends once', async () => {
  const url = await play.start(sam)
  const email = await cardOf(url, 1)
  const told =
    'You are not set up to answer approvals here, so nothing was recorded. Ask the owner of this app to add you.'
  for (const press of ['first', 'second'])
    assert.ok(
      (await play.pressBy(email, 'approve', strangerInTeams)).includes(told),
      `press ${press}`,
    )
  assert.equal((await play.waiting(url))?.id, email.id)
  const seen = await play.until(url, 1)
  assert.equal(named(seen, 'approval.answered').length, 0)
  assert.equal(sent(seen), 0)
  assert.deepEqual(play.cards(email.id), ['open'])
  assert.match(await play.press(email, 'approve'), recorded)
  const invite = await cardOf(url, 2)
  assert.match(await play.press(invite, 'approve'), recorded)
  const whole = await play.whole(url)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.equal(sent(whole), 2)
  const refused = named(whole, 'approval.answer_refused')
  assert.equal(refused.length, 2)
  const why = refused.map(({ value }) => [value?.reason, value?.channelUser])
  assert.deepEqual(why, [
    ['unmapped', strangerInTeams],
    ['unmapped', strangerInTeams],
  ])
  const by = named(whole, 'approval.answered').map(({ value }) => value?.by)
  assert.deepEqual(by, ['jo', 'jo'])
})

// @obligation AC-23
void test('AC-23, F10: two runs started together are decided only by their own cards, and each email carries its own notes', async () => {
  const notesA = 'Notes of run A: Ana sends the budget.'
  const notesB = 'Notes of run B: Ben books the offsite.'
  const [a, b] = await Promise.all([
    play.start(sam, meetingWith(notesA)),
    play.start(sam, meetingWith(notesB)),
  ])
  const [emailA, emailB] = await Promise.all([cardOf(a, 1), cardOf(b, 1)])
  assert.notEqual(emailA.id, emailB.id)
  assert.match(await play.press(emailB, 'approve'), recorded)
  const afterB = await play.until(a, 1)
  assert.equal(named(afterB, 'approval.answered').length, 0)
  assert.equal((await play.waiting(a))?.id, emailA.id)
  assert.match(await play.press(emailA, 'approve'), recorded)
  const [inviteA, inviteB] = await Promise.all([cardOf(a, 2), cardOf(b, 2)])
  assert.match(await play.press(inviteA, 'approve'), recorded)
  assert.match(await play.press(inviteB, 'approve'), recorded)
  const [wholeA, wholeB] = await Promise.all([play.whole(a), play.whole(b)])
  for (const whole of [wholeA, wholeB]) assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.ok(bodyOf(wholeA).includes(notesA) && !bodyOf(wholeA).includes(notesB))
  assert.ok(bodyOf(wholeB).includes(notesB) && !bodyOf(wholeB).includes(notesA))
  for (const whole of [wholeA, wholeB]) {
    const writes = named(whole, 'write.sent').filter(
      ({ value }) => (value?.step as { id?: string } | undefined)?.id === 'sent',
    )
    assert.equal(writes.length, 1)
    assert.equal(named(whole, 'approval.answered').length, 2)
  }
})
