import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { stopLeftovers, type Dev } from './cli-harness.js'
import { type ExampleCopy } from './connectors/example-copies.js'
import { calls, named } from './connectors/lead-follow-up.js'
import {
  guardOf,
  lostAnswerCopy,
  meetingsOf,
  parkedWrites,
  type ParkedWrite,
  personKey,
  playMeetings,
  sent,
  settleParked,
  untilParked,
} from './plays/meeting-follow-up.js'
import type { StreamEvent } from './worker-harness.js'

let copy: ExampleCopy
let dev: Dev
let sam = ''

before(async () => {
  copy = lostAnswerCopy()
  sam = personKey(copy.root, 'sam')
  dev = await playMeetings(copy.root)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  copy.drop()
})

const sends = (seen: readonly StreamEvent[]): number =>
  calls(seen).filter((call) => (call as unknown[])[0] === 'outlook/send-message').length

/**
 * The parked write of the run, read again until GET /api/parked lists it: run.parked is written before the run's
 * parked status is saved, so the first read can come just before it. Each read is one round trip, never a sleep.
 */
async function listedFor(guard: string, url: string): Promise<ParkedWrite | undefined> {
  for (let read = 0; read < 500; read++) {
    const found = (await parkedWrites(guard)).find((one) => url.includes(one.runId))
    if (found) return found
  }
  return undefined
}

// @obligation AC-20
void test('AC-20, F8: a send whose answer is lost parks the run, and settling it as happened goes on to the invite without sending again', async () => {
  const play = meetingsOf(dev)
  const guard = guardOf(dev)
  const url = await play.start(sam)
  await play.until(url, 1)
  const email = await play.waiting(url)
  assert.ok(email, 'the email card waits for an answer')
  assert.match(await play.press(email, 'approve'), /Your answer was recorded/u)

  const parked = await untilParked(url)
  const stop = named(parked, 'run.parked')
  assert.equal(
    stop.length,
    1,
    'a lost send answer must park the run as unknown, not fail it as a plain failure',
  )
  assert.match(JSON.stringify(stop[0]?.value), /send-message/u)
  assert.equal(sent(parked), 1)
  assert.deepEqual(calls(parked).at(-1), ['outlook/send-message', 'failed'])
  assert.equal(sends(parked), 1)

  const mine = await listedFor(guard, url)
  assert.ok(mine, 'GET /api/parked lists the write')
  assert.match(mine.tool, /send-message/u)
  assert.equal(
    mine.unknown,
    `whether ${mine.tool} took effect: it was sent and no answer came back`,
  )

  const settled = await settleParked(guard, mine, { happened: true })
  assert.equal(settled.status, 200, await settled.clone().text())
  await play.until(url, 2)
  const invite = await play.waiting(url)
  assert.ok(invite && invite.id !== email.id, 'the invite card is raised')
  assert.match(await play.press(invite, 'approve'), /Your answer was recorded/u)
  const whole = await play.whole(url)

  assert.equal(whole.at(-1)?.type, 'RUN_FINISHED')
  assert.equal(sends(whole), 1)
  assert.equal(
    calls(whole).filter((call) => (call as unknown[])[0] === 'outlook/create-event').length,
    1,
  )
  const second = await settleParked(guard, mine, { happened: true })
  assert.equal(second.status, 409)
  assert.deepEqual(await second.json(), {
    error: `run ${mine.runId}: the run is not parked on an unknown write`,
  })
  assert.equal(sends(await play.whole(url)), 1)
})
