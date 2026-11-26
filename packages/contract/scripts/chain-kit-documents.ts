/**
 * The documents of the C10 chain kit: the test keys as trust-policy key entries, the current policy, the next policy a
 * case describes by its change, the signed release and the approval statements. Cases name keys, CI identities and
 * digests by short tokens so scripts/c10-chain-specs.json stays data.
 */
import { readFileSync } from 'node:fs'

import { digestOf } from '../src/signing/index.js'
import { bytesOf } from './chain-kit-parts.js'
import { bank, ci, entries, PROJECT, staging, type Json } from './chain-kit-entries.js'

export { keys, type Json } from './chain-kit-entries.js'

/**
 * The current policy of most cases; two-required asks for two signatures on the next one, and with-k also lists a
 * test-scoped presence key of a made-up person.
 */
export const bases: Record<string, Json> = {
  current: {
    schema_version: '1.0.0',
    doc_type: 'baori.trust-policy',
    project: PROJECT,
    sequence: 3,
    previous: `sha256:${'5a'.repeat(32)}`,
    created_at: '2026-06-01T09:00:00Z',
    expires_at: '2027-06-01T09:00:00Z',
    signers_required: 1,
    releases_from: 'both',
    production: { min_presence_keys: 2, two_person_rule: false, approval_expires_after_days: 7 },
    environments: { staging, 'bank-sandbox': bank },
    keys: [entries.A, entries.B, entries.T],
    ci_identities: [],
  },
}
bases['two-required'] = { ...bases.current, signers_required: 2 }
bases['with-k'] = { ...bases.current, keys: [entries.A, entries.B, entries.T, entries.K] }

const OTHER = `sha256:${'6b'.repeat(32)}`
const pick = <T>(table: Record<string, T>, names: unknown): T[] =>
  (names as string[]).map((name) => table[name] as T)

/** The next policy: the base one sequence on, previous its digest, with the case's change applied by token. */
export const nextPolicy = (base: Json, change: Json): Json => {
  const {
    keys: keyNames,
    ci_identities: ciNames,
    staging_reach: reach,
    renewal,
    previous,
    ...rest
  } = change
  const dates =
    renewal === true
      ? { created_at: '2027-05-02T09:00:00Z', expires_at: '2028-05-02T09:00:00Z' }
      : { created_at: '2026-09-01T09:00:00Z', expires_at: '2027-09-01T09:00:00Z' }
  return {
    ...base,
    sequence: Number(base.sequence) + 1,
    previous: previous === 'other' ? OTHER : digestOf(bytesOf(base)),
    ...dates,
    ...(keyNames === undefined ? {} : { keys: pick(entries, keyNames) }),
    ...(ciNames === undefined ? {} : { ci_identities: pick(ci, ciNames) }),
    ...(reach === undefined
      ? {}
      : {
          environments: {
            staging: { ...staging, reach: { ...staging.reach, ...(reach as Json) } },
            'bank-sandbox': bank,
          },
        }),
    ...rest,
  }
}

/** The release every release and approval case signs: a C8 pass fixture naming the current policy. */
export const release: Json = {
  ...(JSON.parse(
    readFileSync(
      new URL('../conformance/release/pass/source-target.json', import.meta.url),
      'utf8',
    ),
  ) as Json),
  trust_policy: digestOf(bytesOf(bases.current)),
}
const digests: Record<string, string> = {
  release: digestOf(bytesOf(release)),
  'other-1': `sha256:${'7c'.repeat(32)}`,
  'other-2': `sha256:${'8d'.repeat(32)}`,
}

/** An approval statement for production under the current policy, with the case's change applied by token. */
export const statement = (change: Json): Json => {
  const { releases, policy_digest: policyDigest, ...rest } = change
  return {
    schema_version: '1.0.0',
    doc_type: 'baori.approval-statement',
    application: PROJECT,
    environment: 'production',
    sequence: 5,
    issued_at: '2026-09-01T09:30:00Z',
    policy_digest:
      policyDigest === 'other' ? `sha256:${'9e'.repeat(32)}` : digestOf(bytesOf(bases.current)),
    releases: pick(digests, releases ?? ['release']),
    ...rest,
  }
}
