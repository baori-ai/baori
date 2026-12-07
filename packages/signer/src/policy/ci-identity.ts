/** The CI identities of a new trust policy (13.5, 13.3 rule 2): exact claims for a keyless one, a public key for a stored one. */
import type { TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { utc } from './text.ts'
import type { CiIdentityInput, PolicyInput } from './types.ts'

type CiIdentity = TrustPolicy['ci_identities'][number]

const sameClaims = (one: CiIdentity, claims: Record<string, unknown>): boolean =>
  JSON.stringify(one.claims) === JSON.stringify(claims)

const claimsOf = (given: CiIdentityInput): Record<string, string | string[]> =>
  Object.fromEntries(
    Object.entries(given.claims).map(([name, value]) => [
      name,
      typeof value === 'string' ? value : [...value],
    ]),
  )

const keylessOf = (
  given: CiIdentityInput,
  kept: CiIdentity | undefined,
  at: string,
): CiIdentity => {
  if (given.publicKey !== undefined)
    throw new Error(
      'A keyless CI identity has no public key. Remove it, or sign with a key, then build again.',
    )
  return {
    provider: given.provider,
    issuer: given.issuer,
    signing: 'keyless',
    claims: claimsOf(given),
    scope: ['test'],
    label: given.label,
    added_at: kept?.added_at ?? at,
  }
}

const keyOf = (given: CiIdentityInput, previous: readonly CiIdentity[], at: string): CiIdentity => {
  if (given.publicKey === undefined || given.publicKey === '')
    throw new Error(
      'A CI identity that signs with a key needs its public key. Give it, then build again.',
    )
  const keyId = digestOf(Buffer.from(given.publicKey, 'base64'))
  return {
    provider: given.provider,
    issuer: given.issuer,
    signing: 'key',
    claims: claimsOf(given),
    scope: ['test'],
    label: given.label,
    public_key: given.publicKey,
    key_id: keyId,
    added_at: previous.find((one) => one.key_id === keyId)?.added_at ?? at,
  }
}

/** One CI identity as the policy lists it; a key identity's key_id is the digest of its public key bytes. */
function ciIdentityOf(
  given: CiIdentityInput,
  previous: readonly CiIdentity[],
  issuedAt: Date,
): CiIdentity {
  const at = utc(given.addedAt ?? issuedAt)
  if (given.signing === 'key') return keyOf(given, previous, at)
  const kept = previous.find(
    (one) =>
      one.signing === 'keyless' && one.issuer === given.issuer && sameClaims(one, claimsOf(given)),
  )
  return keylessOf(given, kept, at)
}

/** The ci_identities block of a new policy: only when given, and then exactly that set, so leaving one out revokes it. */
export function ciIdentitiesOf(input: PolicyInput): Pick<Partial<TrustPolicy>, 'ci_identities'> {
  const { ciIdentities, previous } = input
  if (ciIdentities === undefined) return {}
  return {
    ci_identities: ciIdentities.map((given) =>
      ciIdentityOf(given, previous?.ci_identities ?? [], input.issuedAt),
    ),
  }
}
