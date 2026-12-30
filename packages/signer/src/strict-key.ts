/**
 * The strict key of a project: a presence key with strict scope in the local trust policy. With one such key it is
 * that key; with several (one per person), the helper on this laptop is asked for each in policy order and the first
 * key it holds is the one, so a release is never signed under another person's key.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { readTrustPolicy } from '@baori/contract'

import { releaseInputBroken, releaseNoTrustPolicy, signerHelperReply } from './errors.ts'
import type { ProjectRef } from './types.ts'
import { resolveHelper } from './helper-path.ts'
import { runHelper } from './helper-run.ts'
import type { Laptop } from './places.ts'
import { realStore, replyOf, type PresenceKey } from './presence.ts'

/** The person's local signed trust policy: the exact payload bytes. */
const policyPath = '.baori/trust/trust-policy.json'

function policyKeys(root: string): PresenceKey[] {
  let text: string
  try {
    text = readFileSync(join(root, policyPath), 'utf8')
  } catch {
    throw releaseNoTrustPolicy()
  }
  let read: ReturnType<typeof readTrustPolicy>
  try {
    read = readTrustPolicy(JSON.parse(text))
  } catch {
    throw releaseInputBroken(policyPath, 'it is not JSON')
  }
  if (!read.ok) throw releaseInputBroken(policyPath, 'it does not match the trust policy schema')
  return read.value.keys
    .filter((key) => key.presence && key.scope.includes('strict'))
    .map((key) => ({ keyid: key.key_id, publicKey: key.public_key }))
}

async function heldBy(path: string, key: PresenceKey, laptop: Laptop): Promise<boolean> {
  const line = JSON.stringify({ protocol: 1, op: 'public-key', key_id: key.keyid })
  const reply = replyOf(await runHelper(path, line, laptop))
  if (!reply.ok) return false
  if (!('public_key_base64' in reply)) throw signerHelperReply()
  realStore(reply.store)
  return reply.key_id === key.keyid && reply.public_key_base64 === key.publicKey
}

/** Gives the strictKey a signerChoice needs, reading the project's local trust policy. */
export function policyStrictKey(
  laptop: Laptop,
  installed?: string,
): (project: ProjectRef) => Promise<PresenceKey> {
  return async (project) => {
    const keys = policyKeys(project.root)
    const none = releaseInputBroken(
      policyPath,
      "it names no presence key with strict scope that this laptop holds; add yours with Egret's client",
    )
    if (keys.length <= 1) {
      if (keys[0] === undefined) throw none
      return keys[0]
    }
    const path = await resolveHelper(project, laptop, installed)
    for (const key of keys) if (await heldBy(path, key, laptop)) return key
    throw none
  }
}
