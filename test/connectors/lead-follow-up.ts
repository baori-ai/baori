import assert from 'node:assert/strict'
import { createHmac } from 'node:crypto'
import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { join, relative } from 'node:path'

import { devHeaders, eventsUntil, keyed, repo, startDev, type Dev } from '../cli-harness.js'
import { finished, type StreamEvent } from '../worker-harness.js'

/** The lead follow-up example, played as its own project. */
export const leads = join(repo, 'examples/lead-follow-up')

/** A synthetic client secret the signed deliveries are keyed with; it is no real account's. */
export const fakeSecret = 'fake-hubspot-client-secret-lead-example'

/** The account the example's connection declares, which a signed event must name. */
export const account = 12345678

const json = { 'content-type': 'application/json', ...devHeaders }
const written = /^(?:\.baori|storage)(?:\/|$)/u

/** A fresh copy of the example beside it, with no build output and no store, removed by drop. */
export function leadsCopy(): { root: string; drop: () => void } {
  const root = mkdtempSync(join(repo, 'examples', 'tmp-leads-'))
  cpSync(leads, root, { recursive: true, filter: (from) => !written.test(relative(leads, from)) })
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** The environment with no HubSpot key but the synthetic client secret the webhook is checked with. */
export const playEnv = (): NodeJS.ProcessEnv => ({
  ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('HUBSPOT_'))),
  HUBSPOT_CLIENT_SECRET: fakeSecret,
})

/** Dev of the example on fakes, in its own process group, serving. */
export async function playLeads(root: string): Promise<Dev> {
  const dev = startDev({ cwd: root, env: playEnv(), detached: true })
  await dev.serving()
  return dev
}

export const named = (seen: readonly StreamEvent[], name: string): StreamEvent[] =>
  seen.filter((event) => event.name === name)

/** Each connector call of a run, as tool and outcome. */
export const calls = (seen: readonly StreamEvent[]): unknown[] =>
  named(seen, 'connector.called').map(({ value }) => [value?.tool, value?.outcome])

/** The output of a run's step by its id, if it finished. */
export function outputOf(seen: readonly StreamEvent[], id: string): unknown {
  const done = seen.find(
    (event) => event.type === 'STEP_FINISHED' && event.stepName === id && event.status === 'done',
  )
  return done?.output
}

/** One running example: start a lead, wait on it, and answer its approvals. */
export interface Leads {
  readonly start: (input: object) => Promise<string>
  readonly until: (url: string, count: number) => Promise<StreamEvent[]>
  readonly whole: (url: string) => Promise<StreamEvent[]>
  readonly answer: (url: string, decision: 'approved' | 'declined') => Promise<void>
}

export function runs(api: string): Leads {
  const approvals = `${api.replace(/\/runs$/u, '')}/approvals`
  return {
    async start(input: object): Promise<string> {
      const body = JSON.stringify({ agent: 'follow-up', input })
      const started = await fetch(api, { method: 'POST', headers: json, body })
      assert.equal(started.status, 202)
      return `${api}/${((await started.json()) as { runId: string }).runId}/events`
    },
    until: (url: string, count: number): Promise<StreamEvent[]> =>
      eventsUntil(
        url,
        (seen) => named(seen, 'approval.requested').length >= count || finished(seen),
      ),
    whole: (url: string): Promise<StreamEvent[]> => eventsUntil(url, finished),
    async answer(url: string, decision: 'approved' | 'declined'): Promise<void> {
      const listed = (await (await fetch(approvals, keyed)).json()) as {
        approvals: { id: string; runId: string; revision: number; status: string }[]
      }
      const pending = listed.approvals.find(
        (one) => url.includes(one.runId) && one.status === 'pending',
      )
      assert.ok(pending, 'an approval waits for this run')
      const body = JSON.stringify({ decision, by: 'jo', revision: pending.revision })
      const answered = await fetch(`${approvals}/${pending.id}`, {
        method: 'POST',
        headers: json,
        body,
      })
      assert.equal(answered.status, 200)
    },
  }
}

/** A HubSpot v3 signed delivery of these events to the example's webhook, as HubSpot would send it. */
export function signedDelivery(
  base: string,
  events: readonly object[],
  secret = fakeSecret,
): { url: string; init: RequestInit } {
  const url = `${base}/webhooks/hubspot-leads`
  const body = JSON.stringify(events)
  const stamp = String(Date.now())
  const signature = createHmac('sha256', secret)
    .update(`POST${url}${body}${stamp}`)
    .digest('base64')
  const headers = {
    'content-type': 'application/json',
    'X-HubSpot-Signature-v3': signature,
    'X-HubSpot-Request-Timestamp': stamp,
  }
  return { url, init: { method: 'POST', headers, body } }
}
