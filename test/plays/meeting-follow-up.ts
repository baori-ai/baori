import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'

import { bin, devHeaders, eventsUntil, keyed, repo, startDev, type Dev } from '../cli-harness.js'
import { exampleCopy, type ExampleCopy } from '../connectors/example-copies.js'
import { named } from '../connectors/lead-follow-up.js'
import { finished, type StreamEvent } from '../worker-harness.js'

/** The meeting follow-up example, played as its own project. */
const meetings = join(repo, 'examples/meeting-follow-up/agents')

/** The Teams user id the approvers file maps to jo, the organiser who answers the cards. */
const joInTeams = '0b6c8a47-3d52-4e1f-9a7b-5c2d1e8f4a60'

/** A meeting held on Wednesday 18 November 2026; the fake calendar of the week after is empty. */
export const meeting = {
  notes: 'We agreed two actions: Ana sends the plan, Ben books the venue.',
  attendees: ['ana@example.com', 'ben@example.com'],
  heldOn: '2026-11-18',
}

const json = { 'content-type': 'application/json', ...devHeaders }

/** A meeting with other notes, so two runs started together can be told apart. */
export const meetingWith = (notes: string): typeof meeting => ({ ...meeting, notes })

/** A Teams user id the approvers file does not map to anyone. */
export const strangerInTeams = '7d1e9c20-5b4a-4f38-8c6d-2a9e0b3f1c75'

/** A fresh copy of the example beside it, with no build output and no store, removed by drop. */
export function meetingsCopy(): ExampleCopy {
  return exampleCopy(meetings, 'meetings')
}

/** An address that attended no meeting of the play, which the stranger copy's AI fake drafts to. */
export const strangerAddress = 'mallory@example.net'

/**
 * A fresh copy of the example whose AI fake adds a non-attendee to the draft's recipients,
 * so a run reaches the attendee check with a draft the check must stop. Removed by drop.
 */
export function strangerCopy(): ExampleCopy {
  const copy = exampleCopy(meetings, 'meetings-stranger')
  const fake = join(copy.root, 'app', 'fakes', 'ai.ts')
  const drafted = 'toRecipients: attendees.map((address) => ({ emailAddress: { address } })),'
  const source = readFileSync(fake, 'utf8')
  assert.ok(source.includes(drafted), 'the AI fake drafts to the attendees')
  const toStranger = `toRecipients: [...attendees, '${strangerAddress}'].map((address) => ({ emailAddress: { address } })),`
  writeFileSync(fake, source.replace(drafted, toStranger))
  return copy
}

/** Makes a person's operator key with baori key:create in the project and gives its value. */
export function personKey(root: string, person: string): string {
  const args = [bin, 'key:create', person, '--can', 'operator']
  const made = spawnSync(process.execPath, args, { cwd: root, encoding: 'utf8' })
  assert.equal(made.status, 0, made.stderr)
  const value = made.stdout.trim().split('\n').at(-1) ?? ''
  assert.match(value, /^bk_/u)
  return value
}

/** Dev of the example on fakes, in its own process group, serving; the binary is the testclock launcher for a clock. */
export async function playMeetings(root: string, options: { binary?: string } = {}): Promise<Dev> {
  const dev = startDev({
    cwd: root,
    detached: true,
    ...(options.binary === undefined ? {} : { binary: options.binary }),
  })
  await dev.serving()
  return dev
}

/** The input a step of a run started with, by its id. */
export const inputOf = (seen: readonly StreamEvent[], id: string): Record<string, unknown> =>
  (
    seen.find((event) => event.type === 'STEP_STARTED' && event.stepName === id) as
      { input?: Record<string, unknown> } | undefined
  )?.input ?? {}

/** How many writes a run sent through the guard. */
export const sent = (seen: readonly StreamEvent[]): number => named(seen, 'write.sent').length

/** One approval as the approvals address lists it. */
interface Listed {
  readonly id: string
  readonly runId: string
  readonly revision: number
  readonly status: string
}

/** One running example: start a meeting, wait on it, press its Teams cards and read them. */
export interface Meetings {
  readonly start: (key: string, input?: object) => Promise<string>
  readonly until: (url: string, count: number) => Promise<StreamEvent[]>
  readonly whole: (url: string) => Promise<StreamEvent[]>
  readonly waiting: (url: string) => Promise<Listed | undefined>
  readonly press: (card: Listed, action: string, change?: object) => Promise<string>
  readonly pressBy: (card: Listed, action: string, user: string) => Promise<string>
  readonly cards: (approvalId: string) => string[]
}

/** The example behind a serving dev: its run address, approvals and Teams fake. */
export function meetingsOf(dev: Dev): Meetings {
  const api = dev.value(/Run API: (\S+)/u)
  const guard = api.replace(/\/api\/runs$/u, '')
  return {
    async start(key: string, input: object = meeting): Promise<string> {
      const body = JSON.stringify({ agent: 'meeting-follow-up', input })
      const headers = { ...json, authorization: `Bearer ${key}` }
      const started = await fetch(api, { method: 'POST', headers, body })
      assert.equal(started.status, 202)
      return `${api}/${((await started.json()) as { runId: string }).runId}/events`
    },
    until: (url, count) =>
      eventsUntil(
        url,
        (seen) => named(seen, 'approval.requested').length >= count || finished(seen),
      ),
    whole: (url) => eventsUntil(url, finished),
    async waiting(url: string): Promise<Listed | undefined> {
      const listed = (await (await fetch(`${guard}/api/approvals`, keyed)).json()) as {
        approvals: Listed[]
      }
      return listed.approvals.find((one) => url.includes(one.runId) && one.status === 'pending')
    },
    press: (card, action, change) => pressAs(guard, { card, action, change }),
    pressBy: (card, action, user) => pressAs(guard, { card, action, user }),
    cards: (approvalId) => cardStates(join(dev.root, 'storage', 'baori.db'), approvalId),
  }
}

/** One press of a Teams card: the card, the button or submit, and the change a submit sends. */
interface Pressing {
  readonly card: Listed
  readonly action: string
  readonly change?: object | undefined
  readonly user?: string | undefined
}

/** Presses a card on the Teams fake as a Teams user, jo unless named, and gives the reply. */
async function pressAs(guard: string, { card, action, change, user }: Pressing): Promise<string> {
  const body = JSON.stringify({
    approvalId: card.id,
    revision: card.revision,
    user: user ?? joInTeams,
    action,
    ...(change === undefined ? {} : { change }),
  })
  const pressed = await fetch(`${guard}/api/channels/teams/press`, {
    method: 'POST',
    headers: json,
    body,
  })
  const said = await pressed.text()
  assert.equal(pressed.status, 200, said)
  return said
}

/** The state of each Teams card of an approval, as the guard's own card record holds it. */
function cardStates(file: string, approvalId: string): string[] {
  const store = new DatabaseSync(file, { readOnly: true })
  try {
    const rows = store
      .prepare('SELECT doc FROM cards WHERE approval_id = ? ORDER BY ord')
      .all(approvalId) as { doc: string }[]
    return rows.map(({ doc }) => (JSON.parse(doc) as { state: string }).state)
  } finally {
    store.close()
  }
}

export * from './meeting-follow-up-ops.js'
