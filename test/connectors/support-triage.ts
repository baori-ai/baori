import { createHmac } from 'node:crypto'

import { startDev, type Dev } from '../cli-harness.js'
import type { StreamEvent } from '../worker-harness.js'

/** A synthetic webhook secret the signed Zendesk deliveries are keyed with; it is no real account's. */
const fakeSecret = 'fake-zendesk-webhook-secret-triage-example'

/** The keys a live run would read, left out so the example plays as a new desk plays it: with no key. */
const live = /^(?:ANTHROPIC_|OPENAI_|MISTRAL_|ZENDESK_|SLACK_|BAORI_MEMORY_KEY)/u

const playEnv = (): NodeJS.ProcessEnv => ({
  ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !live.test(key))),
  ZENDESK_WEBHOOK_SECRET: fakeSecret,
})

/** Dev of the example on fakes with no key, in its own process group, serving. */
export async function playDesk(root: string): Promise<Dev> {
  const dev = startDev({ cwd: root, env: playEnv(), detached: true })
  await dev.serving()
  return dev
}

/** A ticket of the shoe shop, as a Zendesk trigger posts it. */
export interface DeskTicket {
  readonly id: string
  readonly customerId: string
  readonly orderId: string
  readonly body: string
}

/** A Zendesk delivery of one ticket to the example's webhook, signed as Zendesk signs it. */
export function signedTicket(
  base: string,
  ticket: DeskTicket,
  secret = fakeSecret,
): { url: string; init: RequestInit } {
  const body = JSON.stringify({ ...ticket, subject: 'Question' })
  const stamp = new Date().toISOString().replace(/\.\d{3}Z$/u, 'Z')
  const signature = createHmac('sha256', secret)
    .update(stamp + body)
    .digest('base64')
  const headers = {
    'content-type': 'application/json',
    'X-Zendesk-Webhook-Signature': signature,
    'X-Zendesk-Webhook-Signature-Timestamp': stamp,
    'X-Zendesk-Webhook-Invocation-Id': `inv-${ticket.id}`,
  }
  return { url: `${base}/webhooks/zendesk`, init: { method: 'POST', headers, body } }
}

/** The last finished event of a step in a run. */
export const stepOf = (
  seen: readonly StreamEvent[],
  step: string,
): { status?: string; output?: unknown } | undefined =>
  seen.findLast((event) => event.type === 'STEP_FINISHED' && event.stepName === step) as
    { status?: string; output?: unknown } | undefined

/** The value of the first custom event of a name in a run. */
export const customOf = (
  seen: readonly StreamEvent[],
  name: string,
): Record<string, unknown> | undefined =>
  seen.find((event) => event.type === 'CUSTOM' && event.name === name)?.value

/** How the run ended, and what it gave back. */
export const endOf = (seen: readonly StreamEvent[]): { outcome?: string; result?: unknown } =>
  (seen.find((event) => event.type === 'RUN_FINISHED') ?? {}) as {
    outcome?: string
    result?: unknown
  }
