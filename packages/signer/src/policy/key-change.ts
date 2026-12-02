/** The ready-made "add a key" and "remove a key" changes: the next trust policy, the same but for its keys. */
import { checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { mismatch, utc } from './text.js'

/** One key of a trust policy. */
export type PolicyKey = TrustPolicy['keys'][number]

/** What both changes need besides the current policy. */
interface ChangeOptions {
  readonly issuedAt: Date
  /** The exact payload bytes of the current policy, as signed. When absent they are JSON.stringify of it. */
  readonly previousBytes?: Uint8Array
}

/** What adding a key needs: the key as the policy holds it. */
export interface AddKeyOptions extends ChangeOptions {
  readonly key: PolicyKey
}

/** What removing a key needs: the id of the key to remove. */
export interface RemoveKeyOptions extends ChangeOptions {
  readonly keyId: string
}

/**
 * The next policy for any change: sequence plus one, previous the digest of the exact current payload bytes,
 * created_at the given time, then the change applied, then the contract check. The change gets a deep copy and gives
 * the whole changed policy back. Builds only, never signs.
 */
export function nextPolicy(
  current: TrustPolicy,
  options: ChangeOptions,
  change: (next: TrustPolicy) => TrustPolicy,
): TrustPolicy {
  const bytes = options.previousBytes ?? new TextEncoder().encode(JSON.stringify(current))
  const next: TrustPolicy = {
    ...structuredClone(current),
    sequence: current.sequence + 1,
    previous: digestOf(bytes),
    created_at: utc(options.issuedAt),
  }
  const built = change(next)
  const checked = checkTrustPolicy(built)
  if (!checked.ok) throw mismatch('the trust policy', checked.problems)
  return built
}

/** Gives the next policy with one more key. Throws a sentence when that key id is already in the policy. */
export function addPolicyKey(current: TrustPolicy, options: AddKeyOptions): TrustPolicy {
  if (current.keys.some((one) => one.key_id === options.key.key_id))
    throw new Error(
      `The key ${options.key.key_id} is already in this trust policy, so there is nothing to add. Leave the policy as it is.`,
    )
  return nextPolicy(current, options, (next) => ({
    ...next,
    keys: [...next.keys, { ...options.key }],
  }))
}

/** Gives the next policy without one key. Throws a sentence when the key is not there or is the last one. */
export function removePolicyKey(current: TrustPolicy, options: RemoveKeyOptions): TrustPolicy {
  if (!current.keys.some((one) => one.key_id === options.keyId))
    throw new Error(
      `The key ${options.keyId} is not in this trust policy, so there is nothing to remove. Check the key id.`,
    )
  if (current.keys.length === 1)
    throw new Error(
      `The key ${options.keyId} is the last key in this trust policy, and a policy needs at least one key. Add another key first.`,
    )
  return nextPolicy(current, options, (next) => ({
    ...next,
    keys: next.keys.filter((one) => one.key_id !== options.keyId),
  }))
}
