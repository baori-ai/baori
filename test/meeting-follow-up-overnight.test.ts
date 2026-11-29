import assert from 'node:assert/strict'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { DatabaseSync } from 'node:sqlite'

import { eventsUntil, stopLeftovers, type Dev } from './cli-harness.js'
import { type ExampleCopy } from './connectors/example-copies.js'
import { calls, named } from './connectors/lead-follow-up.js'
import {
  guardOf,
  meetingsCopy,
  meetingsOf,
  moveClock,
  personKey,
  playMeetings,
  restartMeetings,
  sent,
} from './plays/meeting-follow-up.js'

const launcher = fileURLToPath(new URL('./entries-dev-bin.mjs', import.meta.url))
const day = 24 * 3_600_000

let copy: ExampleCopy
let dev: Dev
let sam = ''

before(() => {
  copy = meetingsCopy()
  sam = personKey(copy.root, 'sam')
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  copy.drop()
})

/** How many reminders the guard's card record holds for an approval's Teams cards. */
function nudges(approvalId: string): number {
  const store = new DatabaseSync(join(copy.root, 'storage', 'baori.db'), { readOnly: true })
  try {
    const rows = store.prepare('SELECT doc FROM cards WHERE approval_id = ?').all(approvalId) as {
      doc: string
    }[]
    return rows.reduce(
      (total, { doc }) => total + ((JSON.parse(doc) as { nudged?: string[] }).nudged?.length ?? 0),
      0,
    )
  } finally {
    store.close()
  }
}

// @obligation AC-19
void test('AC-19, F7: a reminder after a night and a restart comes once, and approving then still sends once', async () => {
  dev = await playMeetings(copy.root, { binary: launcher })
  let play = meetingsOf(dev)
  const url = await play.start(sam)
  const runId = /runs\/([^/]+)\/events/u.exec(url)?.[1] ?? ''
  await play.until(url, 1)
  const email = await play.waiting(url)
  assert.ok(email, 'the email card waits for an answer')

  dev = await restartMeetings(dev, { binary: launcher })
  play = meetingsOf(dev)
  const guard = guardOf(dev)
  const again = `${guard}/api/runs/${runId}/events`
  await moveClock(guard, new Date(Date.now() + day + 3_600_000))
  const reminded = await eventsUntil(again, (seen) => named(seen, 'approval.reminded').length > 0)
  assert.equal(named(reminded, 'approval.reminded').length, 1)
  assert.equal(nudges(email.id), 1)

  const card = await play.waiting(again)
  assert.equal(card?.id, email.id)
  assert.match(await play.press(email, 'approve'), /Your answer was recorded/u)
  await play.until(again, 2)
  const invite = await play.waiting(again)
  assert.ok(invite && invite.id !== email.id, 'the invite card is raised')
  assert.match(await play.press(invite, 'approve'), /Your answer was recorded/u)
  const whole = await play.whole(again)

  assert.equal(whole.at(-1)?.type, 'RUN_FINISHED')
  assert.equal(sent(whole), 2)
  assert.equal(calls(whole).filter((c) => (c as unknown[])[0] === 'outlook/send-message').length, 1)
  assert.equal(calls(whole).filter((c) => (c as unknown[])[0] === 'outlook/create-event').length, 1)
  assert.equal(named(whole, 'approval.reminded').length, 1)
  assert.match(await play.press(email, 'approve'), /already has its answer/u)
  assert.equal(nudges(email.id), 1)
})
