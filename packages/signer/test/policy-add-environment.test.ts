import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkPeopleDocument, checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { addPolicyEnvironment } from '../src/index.ts'

const fixture = JSON.parse(
  readFileSync(join(import.meta.dirname, 'fixtures', 'add-environment.json'), 'utf8'),
) as { previous_policy: string; issued_at: string }
const capped = JSON.parse(fixture.previous_policy) as TrustPolicy
const uncapped = ((): TrustPolicy => {
  const one = structuredClone(capped) as Partial<TrustPolicy>
  delete one.limits
  return one as TrustPolicy
})()
const bytes = Buffer.from(fixture.previous_policy)
const issuedAt = new Date(fixture.issued_at)
const project = capped.project
const environment = {
  name: 'preview',
  reach: {
    people: ['ana@acme-shop.com'],
    domains: ['acme-shop.com'],
    systems: ['preview.crm.acme-shop.com'],
  },
  maxRunsPerDay: 50,
}
const roomy = { ...capped, limits: { ...capped.limits, max_environments: 3 } } as TrustPolicy

// @obligation AC-1
void test('AC-1: an added environment appears with its rules and its own people document', () => {
  const { policy, peopleDocument } = addPolicyEnvironment(roomy, {
    project,
    environment,
    rules: 'strict',
    issuedAt,
    previousBytes: bytes,
  })
  assert.equal(checkTrustPolicy(policy).ok, true)
  assert.equal(policy.sequence, roomy.sequence + 1)
  assert.equal(policy.previous, digestOf(bytes))
  const added = Object.entries(policy.environments).find(([name]) => name === 'preview')?.[1]
  assert.ok(added)
  assert.equal(added.rules, 'strict')
  assert.equal(added.max_runs_per_day, 50)
  assert.deepEqual(added.reach.domains, ['acme-shop.com'])
  assert.equal(added.reach.people_document, peopleDocument.digest)
  assert.equal(digestOf(peopleDocument.bytes), peopleDocument.digest)
  const document: unknown = JSON.parse(Buffer.from(peopleDocument.bytes).toString('utf8'))
  assert.equal(checkPeopleDocument(document).ok, true)
  assert.deepEqual((document as { people: string[] }).people, ['ana@acme-shop.com'])
  assert.equal(peopleDocument.environment, 'preview')
})

// @obligation AC-1
void test('AC-1: every other environment entry and its people digest is byte-identical', () => {
  const { policy } = addPolicyEnvironment(roomy, { project, environment, issuedAt })
  for (const name of Object.keys(roomy.environments))
    assert.equal(
      JSON.stringify(policy.environments[name]),
      JSON.stringify(roomy.environments[name]),
    )
  assert.equal(policy.environments.preview?.rules, 'test')
  assert.equal(Object.keys(policy.environments).length, 3)
  assert.equal(Object.keys(roomy.environments).length, 2)
})

// @obligation AC-1
void test('AC-1: an environment without a run ceiling gets the default of 1000', () => {
  const { policy } = addPolicyEnvironment(uncapped, {
    project,
    environment: { name: 'qa', reach: { people: [], domains: [], systems: [] } },
    issuedAt,
  })
  assert.equal(policy.environments.qa?.max_runs_per_day, 1000)
})

// @obligation AC-2
void test('AC-2: a duplicate environment name is refused with a sentence', () => {
  assert.throws(
    () =>
      addPolicyEnvironment(roomy, {
        project,
        environment: { ...environment, name: 'staging' },
        issuedAt,
      }),
    /The environment staging is already in this trust policy.*Pick another name\./u,
  )
})

// @obligation AC-3
void test('AC-3: a count past limits.max_environments is refused with a sentence', () => {
  assert.throws(
    () => addPolicyEnvironment(capped, { project, environment, issuedAt }),
    /allows 2 environments and already has 2.*Raise the plan limit first\./u,
  )
})

// @obligation AC-3
void test('AC-3: no limits block means no cap', () => {
  const { policy } = addPolicyEnvironment(uncapped, { project, environment, issuedAt })
  assert.equal(Object.keys(policy.environments).length, 3)
})
