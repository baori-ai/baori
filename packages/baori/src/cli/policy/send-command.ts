import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { policySendCi, policySendRefused } from '../../seams/errors.js'
import type { Io } from '../io.js'
import { processEnvironment } from '../../config.js'
import { ciIsSet } from './send-ci.js'
import { runtimeOrigin, sendUsage } from './send-address.js'
import { bundleType, readPolicy } from './send-policy.js'
import { answerOf } from './send-reply.js'
import { policyDigestHeader, serverHeader } from '../../road/client.js'
import { serverIdOf, writeServerRecord } from '../../road/record.js'

/** What baori policy:send was told. */
export interface PolicySendFlags {
  readonly to: string
}

/** What the command reaches outside itself: the environment and the one HTTP call. */
export interface PolicySendSeams {
  readonly env?: Readonly<Record<string, string | undefined>>
  readonly fetch?: typeof fetch
  readonly clock?: () => Date
}

const waitMs = 30_000

/** Reads the flags of baori policy:send: the runtime address, and nothing else. */
export function policySendFlagsOf(args: readonly string[]): PolicySendFlags {
  let values: { to?: string | boolean | undefined }
  try {
    values = parseArgs({
      args: [...args],
      options: { to: { type: 'string' } },
      strict: true,
      allowPositionals: false,
    }).values
  } catch (error) {
    throw badFlag((error as Error).message.replace(/\.$/u, ''), sendUsage)
  }
  if (typeof values.to !== 'string') throw badFlag('baori policy:send needs --to', sendUsage)
  return { to: values.to }
}

/**
 * baori policy:send: puts the signed trust policy of this project on the customer's own runtime and says what it
 * answered. It connects to the given address only, never follows a redirect, and runs only on a person's machine.
 */
export async function policySendCommand(
  flags: PolicySendFlags,
  io: Io,
  seams: PolicySendSeams = {},
): Promise<number> {
  if (ciIsSet(seams.env ?? processEnvironment())) throw policySendCi()
  const origin = runtimeOrigin(flags.to)
  const policy = await readPolicy(io.cwd)
  const send = seams.fetch ?? fetch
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
  io.out(await answerOf(response, policy.sequence))
  const server = serverIdOf(response.headers.get(serverHeader))
  if (await proves(response, policy.digest))
    await writeServerRecord(io.cwd, {
      origin,
      policyDigest: policy.digest,
      recordedAt: (seams.clock?.() ?? new Date()).toISOString(),
      ...(server === undefined ? {} : { server }),
    })
  return 0
}

/**
 * Whether the reply proves the server holds the policy that was sent: it names the same digest, in its
 * baori-policy-digest header or as policy_digest in its answer. Only then is the server recorded as connected.
 */
async function proves(response: Response, digest: string): Promise<boolean> {
  if (response.headers.get(policyDigestHeader) === digest) return true
  try {
    const body = JSON.parse(await response.text()) as { policy_digest?: unknown } | null
    return body?.policy_digest === digest
  } catch {
    return false
  }
}
