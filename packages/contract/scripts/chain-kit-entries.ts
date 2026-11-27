/**
 * The building blocks of the C10 chain kit policies: the test keys as trust-policy key entries by token (A, B, T,
 * T-strict, N), the CI identities by token and the two environments every policy holds.
 */
import { kitKey, type KitKey } from './chain-kit-parts.js'

export type Json = Record<string, unknown>

export const PROJECT = 'P-01M8A2B3C4D5E6F7G8H9J0K1M2'
const PERSON = {
  a: '01M8A2B3C4D5E6F7G8H9J0K1M2',
  b: '01M89HTRXP29V1Q0SWGP814FR5',
  n: '01M8C0000000000000000000N0',
  k: '01M8C0000000000000000000K0',
}

/** The kit keys by name; outside is in no policy and break-glass-n only in a break-glass policy. */
export const keys: Record<string, KitKey> = Object.fromEntries(
  ['laptop-a', 'hardware-b', 'test-key-a', 'outside', 'break-glass-n'].map((name) => [
    name,
    kitKey(name),
  ]),
)
const keyOf = (name: string): KitKey => {
  const found = keys[name]
  if (found === undefined)
    throw new Error(`The kit has no key named ${name}; add it to the key list.`)
  return found
}

interface Entry {
  key: string
  person: string
  scope: string[]
  presence: boolean
  store: string
}
const entry = ({ key, person, scope, presence, store }: Entry): Json => ({
  key_id: keyOf(key).key_id,
  algorithm: 'ecdsa-p256-sha256',
  public_key: keyOf(key).public_key,
  store,
  label: key,
  added_at: '2026-06-01T09:00:00Z',
  scope,
  presence,
  person,
})
const strict = ['test', 'strict']
export const entries: Record<string, Json> = {
  A: entry({
    key: 'laptop-a',
    person: PERSON.a,
    scope: strict,
    presence: true,
    store: 'secure-enclave',
  }),
  B: entry({
    key: 'hardware-b',
    person: PERSON.b,
    scope: strict,
    presence: true,
    store: 'hardware-key',
  }),
  T: entry({
    key: 'test-key-a',
    person: PERSON.a,
    scope: ['test'],
    presence: false,
    store: 'software',
  }),
  'T-strict': entry({
    key: 'test-key-a',
    person: PERSON.a,
    scope: strict,
    presence: false,
    store: 'software',
  }),
  N: entry({
    key: 'break-glass-n',
    person: PERSON.n,
    scope: strict,
    presence: true,
    store: 'secure-enclave',
  }),
}
const presenceOf = (key: string, person: string, scope: string[]): Json =>
  entry({ key, person, scope, presence: true, store: 'secure-enclave' })
/**
 * Entries that rewrite or repeat a key: B with another key's bytes, B moved to A's person, B demoted to test, the
 * outside key as a test-scoped presence key of a made-up person, and A's bytes under a second key id.
 */
Object.assign(entries, {
  'B-swapped': { ...entries.B, public_key: keyOf('outside').public_key },
  'B-as-A': { ...entries.B, person: PERSON.a },
  'B-test': { ...entries.B, scope: ['test'] },
  K: presenceOf('outside', PERSON.k, ['test']),
  'A-twin': { ...presenceOf('laptop-a', PERSON.k, ['test']), key_id: keyOf('outside').key_id },
})
const github = {
  provider: 'github',
  issuer: 'https://token.actions.githubusercontent.com',
  signing: 'keyless',
  claims: {
    repository_id: '123456',
    repository_owner_id: '654321',
    job_workflow_ref: 'acme/shop/.github/workflows/release.yml@refs/heads/main',
    ref: 'refs/heads/main',
    event_name: 'push',
  },
  scope: ['test'],
  label: 'GitHub release workflow',
  added_at: '2026-06-01T09:00:00Z',
}
export const ci: Record<string, Json> = {
  github,
  'github-name-only': {
    ...github,
    claims: { repository: 'acme/shop', ref: 'refs/heads/main', event_name: 'push' },
  },
}
export const staging = {
  rules: 'test',
  reach: {
    people_document: `sha256:${'1a'.repeat(32)}`,
    domains: ['acme-shop.com'],
    systems: [],
  },
  max_runs_per_day: 1000,
}
export const bank = {
  rules: 'strict',
  reach: {
    people_document: `sha256:${'2b'.repeat(32)}`,
    domains: [],
    systems: [{ host: 'api.sandbox.bank.example', data: 'test' }],
  },
  max_runs_per_day: 200,
}
