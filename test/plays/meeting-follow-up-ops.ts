import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { devHeaders, eventsUntil, keyed, repo, startDev, type Dev } from '../cli-harness.js'
import { exampleCopy, type ExampleCopy } from '../connectors/example-copies.js'
import { named } from '../connectors/lead-follow-up.js'
import { finished, type StreamEvent } from '../worker-harness.js'

const meetings = join(repo, 'examples/meeting-follow-up/agents')
const json = { 'content-type': 'application/json', ...devHeaders }

/** A fresh copy of the example whose send-message tool loses its answer: the call throws, so the guard sees none. */
export function lostAnswerCopy(): ExampleCopy {
  const copy = exampleCopy(meetings, 'meetings-lost-answer')
  const source = [
    "import { tool } from 'baori'",
    "import { Tool } from 'baori/testing'",
    '',
    "Tool.fake(tool('outlook/send-message'), () => {",
    "  throw new Error('network cut during send')",
    '})',
    '',
  ].join('\n')
  writeFileSync(join(copy.root, 'app', 'fakes', 'send.ts'), source)
  return copy
}

/** Stops dev, the guard and the worker with Ctrl+C and waits until dev has ended. */
export async function stopMeetings(dev: Dev): Promise<void> {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  assert.deepEqual(await dev.ended, { code: 0, signal: null })
}

/** Stops dev and starts it again on the same project and store. */
export async function restartMeetings(dev: Dev, options: { binary?: string } = {}): Promise<Dev> {
  await stopMeetings(dev)
  const next = startDev({
    cwd: dev.root,
    detached: true,
    ...(options.binary === undefined ? {} : { binary: options.binary }),
  })
  await next.serving()
  return next
}

/** The guard's address of a serving dev. */
export const guardOf = (dev: Dev): string =>
  dev.value(/Run API: (\S+)/u).replace(/\/api\/runs$/u, '')

/** Moves the testclock guard's clock to a time, with the dev key. */
export async function moveClock(guard: string, now: Date): Promise<void> {
  const moved = await fetch(`${guard}/api/clock`, {
    method: 'POST',
    headers: json,
    body: JSON.stringify({ now: now.toISOString() }),
  })
  assert.equal(moved.status, 200, await moved.text())
}

/** An owner's sign-in command on the guard, with the dev key, and its answer. */
async function signInCommand(guard: string, verb: string, body: object): Promise<Response> {
  return fetch(`${guard}/api/sign-in/${verb}`, {
    method: 'POST',
    headers: json,
    body: JSON.stringify(body),
  })
}

/** Signs a person in to a connection on the guard's fakes, as they would by opening their link. */
export async function signInAs(guard: string, person: string, connection: string): Promise<void> {
  const minted = await signInCommand(guard, 'link', { connection, actor: person })
  assert.equal(minted.status, 200, await minted.clone().text())
  const { address } = (await minted.json()) as { address: string }
  const link = new URL(address).searchParams.get('link') ?? ''
  const start = await fetch(`${guard}/sign-in/start`, {
    method: 'POST',
    body: new URLSearchParams({ link }),
    redirect: 'manual',
  })
  const location = new URL(start.headers.get('location') ?? '', guard)
  const back = await fetch(`${guard}${location.pathname}${location.search}`)
  assert.match(await back.text(), /signed in/iu)
}

/** Withdraws a person's sign-in to a connection, as the owner does. */
export async function withdrawSignIn(
  guard: string,
  person: string,
  connection: string,
): Promise<void> {
  const done = await signInCommand(guard, 'withdraw', { connection, actor: person })
  assert.equal(done.status, 200, await done.text())
}

/** One write a run parked on because its answer was lost. */
export interface ParkedWrite {
  readonly runId: string
  readonly tool: string
  readonly operationId: string
  readonly unknown: string
}

/** Reads the guard's parked writes with the dev key. */
export async function parkedWrites(guard: string): Promise<ParkedWrite[]> {
  const listed = await fetch(`${guard}/api/parked`, keyed)
  assert.equal(listed.status, 200)
  return ((await listed.json()) as { parked: ParkedWrite[] }).parked
}

/** Settles a parked write: whether it happened, said by a person. Gives the response for a second try to inspect. */
export async function settleParked(
  guard: string,
  parked: ParkedWrite,
  said: { happened: boolean; by?: string },
): Promise<Response> {
  return fetch(`${guard}/api/parked/${parked.runId}`, {
    method: 'POST',
    headers: json,
    body: JSON.stringify({
      operationId: parked.operationId,
      happened: said.happened,
      by: said.by ?? 'jo',
    }),
  })
}

/** A run's events up to the first time it parks, or finishes. */
export const untilParked = (url: string): Promise<StreamEvent[]> =>
  eventsUntil(url, (seen) => named(seen, 'run.parked').length > 0 || finished(seen))
