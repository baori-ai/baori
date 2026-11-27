import { policySendRefused } from '../../seams/errors.js'
import { policyDigestHeader, serverHeader } from '../../road/client.js'
import { serverIdOf, writeServerRecord } from '../../road/record.js'
import { runtimeOrigin } from '../policy/send-address.js'
import { bundleType } from '../policy/send-policy.js'
import { answerOf } from '../policy/send-reply.js'
import type { FirstPolicy } from './first-policy.js'

const waitMs = 30_000
const enrolled = 'first-policy-already-enrolled'

/** What the runtime said to the first policy: kept, or it already holds another one. */
export type FirstSent =
  { readonly kind: 'kept'; readonly said: string } | { readonly kind: 'other' }

function codeOf(text: string): string {
  try {
    return (JSON.parse(text) as { code?: unknown } | null)?.code === enrolled ? enrolled : ''
  } catch {
    return ''
  }
}

function digestOfReply(text: string, response: Response): string {
  const named = response.headers.get(policyDigestHeader)
  if (named !== null) return named
  try {
    return String((JSON.parse(text) as { policy_digest?: unknown } | null)?.policy_digest)
  } catch {
    return ''
  }
}

/** What sending the first policy needs: the address, the policy, the project folder, the one HTTP call and the clock. */
export interface FirstSend {
  readonly to: string
  readonly policy: FirstPolicy
  readonly root: string
  readonly send: typeof fetch
  readonly now: () => Date
}

/** Puts the first policy on PUT /_baori/v1/policies/{digest} of the runtime, once, and records the server it proves. */
export async function sendFirstPolicy({
  to,
  policy,
  root,
  send,
  now,
}: FirstSend): Promise<FirstSent> {
  const origin = runtimeOrigin(to)
  let response: Response
  try {
    response = await send(`${origin}/_baori/v1/policies/${policy.digest}`, {
      method: 'PUT',
      headers: { 'content-type': bundleType },
      body: new Uint8Array(policy.bundle),
      redirect: 'error',
      signal: AbortSignal.timeout(waitMs),
    })
  } catch {
    throw policySendRefused(
      'unreachable',
      `Nothing answered at ${origin}. Check the address and that the runtime is up.`,
    )
  }
  const text = await response.text()
  if (response.status === 409 && codeOf(text) === enrolled) return { kind: 'other' }
  const said = await answerOf(new Response(text, { status: response.status }), policy.sequence)
  if (digestOfReply(text, response) === policy.digest) {
    const server = serverIdOf(response.headers.get(serverHeader))
    await writeServerRecord(root, {
      origin,
      policyDigest: policy.digest,
      recordedAt: now().toISOString(),
      ...(server === undefined ? {} : { server }),
    })
  }
  return { kind: 'kept', said }
}
