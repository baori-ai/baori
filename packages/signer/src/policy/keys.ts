import type { TrustPolicy } from '@baori/contract'

import { newPersonId } from './person.ts'
import { utc } from './text.ts'
import type { PolicyInput, RandomBytes } from './types.ts'

type Key = TrustPolicy['keys'][number]

const scopesOf = (scopes: readonly string[]): Key['scope'] => {
  const kept = (['test', 'strict'] as const).filter((scope) => scopes.includes(scope))
  if (kept.length === 0 || kept.length !== new Set(scopes).size)
    throw new Error('A key scope is test, strict or both. Fix the key, then build again.')
  return kept
}

const personOf = (
  persons: ReadonlyMap<string, string>,
  samePersonAs: string | undefined,
  fresh: () => string,
): string => {
  if (samePersonAs === undefined) return fresh()
  const person = persons.get(samePersonAs)
  if (person === undefined)
    throw new Error(
      `${samePersonAs} is not a key of this policy. Name a key that is already in it, then build again.`,
    )
  return person
}

/** The keys the new policy lists, in the order given. */
export function keysOf(input: PolicyInput, randomBytes: RandomBytes, now: () => Date): Key[] {
  const before = new Map((input.previous?.keys ?? []).map((key) => [key.key_id, key]))
  const persons = new Map([...before].map(([id, key]) => [id, key.person]))
  return input.keys.map((given) => {
    const scope = scopesOf(given.scopes)
    const kept = before.get(given.keyId)
    if (kept !== undefined) return { ...kept, scope }
    const person = personOf(persons, given.samePersonAs, () => newPersonId(randomBytes, now))
    persons.set(given.keyId, person)
    const presence = scope.includes('strict')
    return {
      key_id: given.keyId,
      algorithm: 'ecdsa-p256-sha256',
      public_key: given.publicKey,
      store: presence ? 'secure-enclave' : 'software',
      label: presence ? 'Presence key' : 'Test key',
      added_at: utc(input.issuedAt),
      scope,
      presence,
      person,
    }
  })
}
