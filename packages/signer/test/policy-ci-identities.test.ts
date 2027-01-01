import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { test } from 'node:test'

import { digestOf } from '@baori/contract/signing'

import { buildPolicy, type PolicyInput } from '../src/index.ts'
import type { CiIdentityInput } from '../src/policy/types.ts'

const project = 'P-01M8A2B3C4D5E6F7G8H9J0K1M2'
const issuedAt = new Date('2026-11-26T09:12:00.000Z')
const expiresAt = new Date('2027-11-26T09:12:00.000Z')
const keyA = `sha256:${'a'.repeat(64)}`
const publicKey = Buffer.from(
  generateKeyPairSync('ec', { namedCurve: 'P-256' }).publicKey.export({
    type: 'spki',
    format: 'der',
  }),
).toString('base64')
const randomBytes = (size: number): Uint8Array => Uint8Array.from({ length: size }, (_, at) => at)

const base = (extra: Partial<PolicyInput> = {}): PolicyInput => ({
  project,
  environments: [
    {
      name: 'staging',
      reach: { people: ['qa@acme-shop.com'], domains: ['acme-shop.com'], systems: [] },
    },
  ],
  keys: [
    {
      keyId: keyA,
      publicKey: 'MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEexample',
      scopes: ['test', 'strict'],
      store: 'secure-enclave',
    },
  ],
  issuedAt,
  expiresAt,
  ...extra,
})

const circle: CiIdentityInput = {
  provider: 'circleci',
  issuer: 'https://oidc.circleci.com/org/0d1e2f3a-0000-4000-8000-000000000001',
  signing: 'keyless',
  claims: {
    'oidc.circleci.com/project-id': 'p-1',
    'oidc.circleci.com/org-id': 'o-1',
    'oidc.circleci.com/checkout-source': 'github.com/acme/shop',
  },
  label: 'CircleCI shop',
}
const stored: CiIdentityInput = {
  provider: 'bitbucket',
  issuer: 'https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc',
  signing: 'key',
  claims: { repositoryUuid: '{1}', workspaceUuid: '{2}', pipelineUuid: '{3}' },
  publicKey,
  label: 'Bitbucket stored key',
}

// @obligation AC-63
void test('AC-63: a CI identity given to the builder is carried into ci_identities, and a key identity gets the digest of its public key as key_id', () => {
  const { policy } = buildPolicy(base({ ciIdentities: [circle, stored] }), randomBytes)
  assert.deepEqual(
    policy.ci_identities.map((one) => [one.provider, one.signing, one.issuer, one.added_at]),
    [
      ['circleci', 'keyless', circle.issuer, '2026-11-26T09:12:00Z'],
      ['bitbucket', 'key', stored.issuer, '2026-11-26T09:12:00Z'],
    ],
  )
  const keyed = policy.ci_identities.filter((one) => one.signing === 'key')
  assert.deepEqual(
    keyed.map((one) => [one.public_key, one.key_id, one.scope]),
    [[publicKey, digestOf(Buffer.from(publicKey, 'base64')), ['test']]],
  )
})

// @obligation AC-63
void test('AC-63: with no ciIdentities the previous ones carry over, and a given list is the whole set so leaving one out revokes it', () => {
  const first = buildPolicy(base({ ciIdentities: [circle, stored] }), randomBytes).policy
  const kept = buildPolicy(base({ previous: first }), randomBytes).policy
  assert.deepEqual(kept.ci_identities, first.ci_identities)
  const later = new Date('2026-12-01T00:00:00.000Z')
  const revoked = buildPolicy(
    base({ previous: first, ciIdentities: [{ ...circle, addedAt: later }] }),
    randomBytes,
  ).policy
  assert.deepEqual(
    revoked.ci_identities.map((one) => [one.provider, one.added_at]),
    first.ci_identities.slice(0, 1).map((one) => [one.provider, one.added_at]),
  )
  assert.deepEqual(
    buildPolicy(base({ previous: first, ciIdentities: [] }), randomBytes).policy.ci_identities,
    [],
  )
})

// @obligation AC-63
void test('AC-63: a key identity without a public key and a keyless one with a key are refused in plain words', () => {
  const without: CiIdentityInput = { ...stored, publicKey: '' }
  assert.throws(
    () => buildPolicy(base({ ciIdentities: [without] }), randomBytes),
    /needs its public key/u,
  )
  assert.throws(
    () => buildPolicy(base({ ciIdentities: [{ ...circle, publicKey }] }), randomBytes),
    /no public key/u,
  )
  assert.throws(
    () => buildPolicy(base({ ciIdentities: [{ ...circle, claims: { a: 'b' } }] }), randomBytes),
    /trust policy/u,
  )
})
