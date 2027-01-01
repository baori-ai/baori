import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkPeopleDocument, checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { buildPolicy, newPersonId, type PolicyInput } from '../src/index.ts'

const project = 'P-01M8A2B3C4D5E6F7G8H9J0K1M2'
const issuedAt = new Date('2026-11-26T09:12:00.000Z')
const expiresAt = new Date('2027-11-26T09:12:00.000Z')
const keyA = `sha256:${'a'.repeat(64)}`
const keyB = `sha256:${'b'.repeat(64)}`
const callerKey =
  'MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAELu01ftjYLxKRLuTbO0LIjJLS6kHB7XXQVT7uy7IyJ9Vqj3LW+/ztRK+Ba+kzw12Fx+TcX4Dw0sNopfx3AXO/AQ=='
const keyC = `sha256:${'c'.repeat(64)}`
const publicKey = 'MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEexample'

let next = 0
const counter = (): ((size: number) => Uint8Array) => (size) =>
  Uint8Array.from({ length: size }, () => (next += 1))

const base = (): PolicyInput => ({
  project,
  environments: [
    {
      name: 'staging',
      reach: {
        people: ['qa.lead@acme-shop.com', '+31612345678'],
        domains: ['acme-shop.com'],
        systems: ['staging.crm.acme-shop.com'],
      },
      maxRunsPerDay: 500,
    },
  ],
  keys: [{ keyId: keyA, publicKey, scopes: ['test', 'strict'], store: 'secure-enclave' }],
  issuedAt,
  expiresAt,
})

// @obligation UE-10
// @obligation AC-15
void test('UE-10: a policy built without limits or calls has neither and validates', () => {
  const built = buildPolicy(base(), counter(), () => issuedAt)
  assert.equal(checkTrustPolicy(built.policy).ok, true)
  assert.ok(!('limits' in built.policy))
  assert.ok(!('calls' in built.policy))
  assert.equal(built.policy.sequence, 1)
  assert.equal(built.policy.previous, null)
  assert.equal(built.policy.environments.staging?.max_runs_per_day, 500)
})

// @obligation UE-10
// @obligation AC-15
void test('UE-10: limits and calls appear when given', () => {
  const input: PolicyInput = {
    ...base(),
    environments: [
      ...base().environments,
      { name: 'qa', reach: { people: [], domains: [], systems: [] } },
    ],
    limits: { maxEnvironments: 3, maxRunsPerDay: 900 },
    calls: [
      { callerEnvironment: 'qa', calleeEnvironment: 'staging', callerKey, entries: ['lookup'] },
    ],
  }
  const { policy } = buildPolicy(input, counter())
  assert.deepEqual(policy.limits, { max_environments: 3, max_runs_per_day: 900 })
  assert.equal(policy.calls?.[0]?.callee_environment, 'staging')
  assert.equal(policy.calls[0].caller_key, callerKey)
  assert.equal(policy.environments.qa?.max_runs_per_day, 900)
  const noCeiling = buildPolicy({ ...input, limits: { maxEnvironments: 3 } }, counter())
  assert.deepEqual(noCeiling.policy.limits, { max_environments: 3 })
  assert.equal(noCeiling.policy.environments.qa?.max_runs_per_day, 1000)
  assert.throws(
    () =>
      buildPolicy(
        {
          ...input,
          calls: [
            { callerEnvironment: 'x', calleeEnvironment: 'staging', callerKey, entries: ['a'] },
          ],
        },
        counter(),
      ),
    /does not match the contract/u,
  )
})

// @obligation UE-10
// @obligation AC-15
void test('UE-10: a new key gets a random person, samePersonAs shares it, a previous key keeps it', () => {
  const first = buildPolicy(base(), counter(), () => issuedAt).policy
  const person = first.keys[0]?.person ?? ''
  assert.match(person, /^[0-9A-HJKMNP-TV-Z]{26}$/u)
  const next = buildPolicy(
    {
      ...base(),
      previous: first,
      keys: [
        { keyId: keyA, publicKey, scopes: ['test'] },
        { keyId: keyB, publicKey, scopes: ['test'], samePersonAs: keyA },
        { keyId: keyC, publicKey, scopes: ['test'] },
      ],
    },
    counter(),
    () => issuedAt,
  ).policy
  assert.equal(next.sequence, 2)
  assert.equal(next.previous, digestOf(new TextEncoder().encode(JSON.stringify(first))))
  assert.deepEqual(next.keys[0]?.scope, ['test'])
  assert.equal(next.keys[0].person, person)
  assert.equal(next.keys[1]?.person, person)
  assert.equal(next.keys[1].presence, false)
  assert.equal(next.keys[1].store, 'software')
  assert.notEqual(next.keys[2]?.person, person)
  assert.throws(
    () =>
      buildPolicy(
        { ...base(), keys: [{ keyId: keyB, publicKey, scopes: ['test'], samePersonAs: keyC }] },
        counter(),
      ),
    /is not a key of this policy/u,
  )
  assert.throws(
    () =>
      buildPolicy(
        { ...base(), keys: [{ keyId: keyB, publicKey, scopes: ['production'] }] },
        counter(),
      ),
    /test, strict or both/u,
  )
})

// @obligation UE-10
// @obligation AC-15
void test('UE-10: people documents come back by digest and the policy holds no inline people', () => {
  const built = buildPolicy(base(), counter())
  const [document] = built.peopleDocuments
  assert.ok(document !== undefined)
  assert.equal(document.environment, 'staging')
  assert.equal(document.digest, digestOf(document.bytes))
  assert.equal(built.policy.environments.staging?.reach.people_document, document.digest)
  assert.ok(!JSON.stringify(built.policy).includes('qa.lead@acme-shop.com'))
  const parsed: unknown = JSON.parse(new TextDecoder().decode(document.bytes))
  assert.equal(checkPeopleDocument(parsed).ok, true)
  assert.throws(
    () =>
      buildPolicy(
        {
          ...base(),
          environments: [
            { name: 'staging', reach: { people: ['Ann Smith'], domains: [], systems: [] } },
          ],
        },
        counter(),
      ),
    /people of staging/u,
  )
  const kept: TrustPolicy = built.policy
  const again = buildPolicy({ ...base(), previous: kept }, counter())
  assert.equal(again.policy.environments.staging?.rules, 'test')
})

// @obligation UE-10
void test('UE-10: newPersonId is a ULID of the clock and the random bytes', () => {
  const id = newPersonId(
    () => new Uint8Array(10),
    () => new Date(0),
  )
  assert.equal(id, '0'.repeat(26))
  const later = newPersonId(counter(), () => new Date(1_700_000_000_000))
  assert.match(later, /^[0-9A-HJKMNP-TV-Z]{26}$/u)
  assert.match(newPersonId(), /^[0-9A-HJKMNP-TV-Z]{26}$/u)
})

const environmentsFile = {
  schema_version: '1.0.0',
  doc_type: 'baori.environments',
  environments: {
    staging: { rules: 'test', limits: { max_runs_per_day: 300 } },
    qa: {
      rules: 'test',
      reach: { domains: ['acme-shop.com'], systems: ['qa.crm.acme-shop.com'] },
      limits: { max_runs_per_day: 40 },
    },
    production: { rules: 'production' },
  },
} as const satisfies PolicyInput['environmentsFile']

/** One environment of a built policy, which must be there. */
const environmentOf = (policy: TrustPolicy, name: string): TrustPolicy['environments'][string] => {
  const environment = policy.environments[name]
  assert.ok(environment, `no ${name} in the policy`)
  return environment
}

// @obligation AC-26
void test('AC-26: an environments file with two environments gives a policy holding both with their limits', () => {
  const input = { ...base(), environments: [], environmentsFile }
  const built = buildPolicy(input, counter(), () => issuedAt)
  assert.equal(checkTrustPolicy(built.policy).ok, true)
  const staging = environmentOf(built.policy, 'staging')
  const qa = environmentOf(built.policy, 'qa')
  assert.deepEqual(Object.keys(built.policy.environments), ['staging', 'qa'])
  assert.deepEqual([staging.max_runs_per_day, qa.max_runs_per_day], [300, 40])
  assert.deepEqual(qa.reach.domains, ['acme-shop.com'])
  assert.deepEqual(qa.reach.systems, [{ host: 'qa.crm.acme-shop.com', data: 'test' }])
  const documents = built.peopleDocuments.map((one) => one.environment)
  assert.deepEqual(documents, ['staging', 'qa'])
})

// @obligation AC-26
void test('AC-26: a named environment keeps its reach and limit, and takes the file limit when it sets none', () => {
  const { policy } = buildPolicy({ ...base(), environmentsFile }, counter(), () => issuedAt)
  const staging = environmentOf(policy, 'staging')
  assert.deepEqual(
    [staging.max_runs_per_day, environmentOf(policy, 'qa').max_runs_per_day],
    [500, 40],
  )
  assert.deepEqual(staging.reach.domains, ['acme-shop.com'])
  const plain = { name: 'staging', reach: { people: [], domains: [], systems: [] } }
  const fromFile = buildPolicy({ ...base(), environments: [plain], environmentsFile }, counter())
  assert.equal(environmentOf(fromFile.policy, 'staging').max_runs_per_day, 300)
})
