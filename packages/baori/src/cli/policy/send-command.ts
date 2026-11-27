import { policySendCi } from '../../seams/errors.js'
import type { Io } from '../io.js'
import { processEnvironment } from '../../config.js'
import { ciIsSet } from './send-ci.js'
import { runtimeOrigin, sendUsage, toFlagOf } from './send-address.js'
import { putPolicy, readPolicy } from './send-policy.js'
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

/** Reads the flags of baori policy:send: the runtime address, and nothing else. */
export function policySendFlagsOf(args: readonly string[]): PolicySendFlags {
  return { to: toFlagOf(args, 'baori policy:send', sendUsage) }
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
  const response = await putPolicy({
    send: seams.fetch ?? fetch,
    origin,
    digest: policy.digest,
    bundle: policy.bundle,
  })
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
