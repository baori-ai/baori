import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { stopLeftovers, type Dev } from './cli-harness.js'
import { type ExampleCopy } from './connectors/example-copies.js'
import { named } from './connectors/lead-follow-up.js'
import {
  guardOf,
  meetingsCopy,
  meetingsOf,
  personKey,
  playMeetings,
  sent,
  signInAs,
  withdrawSignIn,
  type Meetings,
} from './plays/meeting-follow-up.js'

let copy: ExampleCopy
let dev: Dev
let play: Meetings
let guard = ''
let sam = ''
let kim = ''

const recorded = /Your answer was recorded/u

before(async () => {
  copy = meetingsCopy()
  sam = personKey(copy.root, 'sam')
  kim = personKey(copy.root, 'kim')
  dev = await playMeetings(copy.root)
  play = meetingsOf(dev)
  guard = guardOf(dev)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  copy.drop()
})

/** Waits for a run's next card and gives the one waiting on an answer. */
async function cardOf(url: string, count: number) {
  await play.until(url, count)
  const card = await play.waiting(url)
  assert.ok(card, `card ${String(count)} waits for an answer`)
  return card
}

// @obligation AC-22
void test('AC-22, F9: a withdrawn sign-in stops the next run at its first Outlook step, and signing in again lets a new run send once', async () => {
  await signInAs(guard, 'sam', 'outlook')
  await withdrawSignIn(guard, 'sam', 'outlook')

  const refused = await play.whole(await play.start(sam))
  assert.equal(refused.at(-1)?.type, 'RUN_ERROR')
  assert.equal(refused.at(-1)?.code, 'tool_failed')
  const failed = refused.find(
    (event) => event.type === 'STEP_FINISHED' && event.status === 'failed',
  )
  assert.ok(failed, 'a step failed')
  assert.equal(failed.stepName, 'events')
  assert.match(
    String(failed.error),
    /connection outlook needs sam to sign in again, because the sign-in was withdrawn/u,
  )
  assert.match(String(failed.error), /start the run again/u)
  assert.equal(named(refused, 'approval.requested').length, 0)
  assert.equal(sent(refused), 0)

  await signInAs(guard, 'sam', 'outlook')
  const url = await play.start(sam)
  assert.match(await play.press(await cardOf(url, 1), 'approve'), recorded)
  assert.match(await play.press(await cardOf(url, 2), 'approve'), recorded)
  const whole = await play.whole(url)
  assert.equal(whole.at(-1)?.outcome, 'completed')
  assert.equal(named(whole, 'write.sent').length, 2)
  const starts = (id: string): number =>
    whole.filter((event) => event.type === 'STEP_STARTED' && event.stepName === id).length
  assert.equal(starts('sent'), 1)
  assert.equal(starts('event'), 1)
})

// @obligation AC-22
void test('AC-22, F9: a person who never signed in still runs to the first card as before', async () => {
  const url = await play.start(kim)
  await play.until(url, 1)
  assert.ok(await play.waiting(url), 'the card waits for an answer')
})
