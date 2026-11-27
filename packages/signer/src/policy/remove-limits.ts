/** The ready-made "remove plan limits" change (FR-17): the next trust policy, the same but without limits. */
import { checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { mismatch, utc } from './text.js'

/** What the change needs besides the current policy. */
export interface RemoveLimitsOptions {
  readonly issuedAt: Date
  /** The exact payload bytes of the current policy, as signed. When absent they are JSON.stringify of it. */
  readonly previousBytes?: Uint8Array
}

/**
 * Gives the next policy without its plan limits: sequence plus one, previous the digest of the exact current payload
 * bytes, created_at the given time, and every other field as it was. Throws a sentence when there are no limits.
 */
export function removePlanLimits(current: TrustPolicy, options: RemoveLimitsOptions): TrustPolicy {
  if (current.limits === undefined)
    throw new Error(
      'This trust policy has no plan limits, so there is nothing to remove. Leave the policy as it is.',
    )
  const bytes = options.previousBytes ?? new TextEncoder().encode(JSON.stringify(current))
  const next: TrustPolicy = {
    ...current,
    sequence: current.sequence + 1,
    previous: digestOf(bytes),
    created_at: utc(options.issuedAt),
  }
  delete next.limits
  const checked = checkTrustPolicy(next)
  if (!checked.ok) throw mismatch('the trust policy', checked.problems)
  return next
}
