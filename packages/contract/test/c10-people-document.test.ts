import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkPeopleDocument,
  checkTrustPolicy,
  policyRuleProblems,
  readPeopleDocument,
  readTrustPolicy,
} from '../src/index.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json
const example = read('conformance/trust-policy/pass/example.json')
const envs = example.environments as Record<string, Json>
const staging = envs.staging ?? {}
const reach = staging.reach as Json
const callerKey =
  'MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAELu01ftjYLxKRLuTbO0LIjJLS6kHB7XXQVT7uy7IyJ9Vqj3LW+/ztRK+Ba+kzw12Fx+TcX4Dw0sNopfx3AXO/AQ=='
const withStaging = (change: Json): Json => ({
  ...example,
  environments: { ...envs, staging: { ...staging, ...change } },
})

// @obligation UE-03
// @obligation AC-3
void test('UE-03 AC-3: a policy with inline people or without people_document fails', () => {
  assert.ok(checkTrustPolicy(example).ok)
  const inline = withStaging({ reach: { ...reach, people: ['qa.lead@acme-shop.com'] } })
  assert.equal(checkTrustPolicy(inline).ok, false)
  const { people_document: dropped, ...noDocument } = reach
  assert.match(String(dropped), /^sha256:[0-9a-f]{64}$/)
  assert.equal(checkTrustPolicy(withStaging({ reach: noDocument })).ok, false)
  assert.equal(readTrustPolicy(withStaging({ reach: noDocument })).ok, false)
  const notDigest = withStaging({ reach: { ...reach, people_document: 'qa.lead@acme-shop.com' } })
  assert.equal(checkTrustPolicy(notDigest).ok, false)
})

// @obligation UE-03
// @obligation AC-3
void test('UE-03 AC-3: limits need max_environments, and no environment runs above the plan', () => {
  const limited = (limits: Json): Json => ({ ...example, limits })
  assert.ok(checkTrustPolicy(limited({ max_environments: 3 })).ok, 'absent max runs is unlimited')
  assert.equal(checkTrustPolicy(limited({ max_runs_per_day: 1000 })).ok, false)
  assert.equal(checkTrustPolicy(limited({ max_environments: 0 })).ok, false)
  assert.equal(checkTrustPolicy(limited({ max_environments: 3, extra: 1 })).ok, false)
  const over = limited({ max_environments: 3, max_runs_per_day: 500 })
  const result = checkTrustPolicy(over) as { ok: boolean; problems?: unknown }
  assert.equal(result.ok, false)
  assert.deepEqual(result.problems, [
    {
      path: '/environments/staging/max_runs_per_day',
      message: 'staging allows 1000 runs a day, but the plan allows 500. Lower it.',
    },
  ])
  assert.ok(readTrustPolicy(over).ok, 'a reader reads by the schema alone')
  assert.ok(checkTrustPolicy(limited({ max_environments: 3, max_runs_per_day: 1000 })).ok)
})

// @obligation UE-03
// @obligation AC-3
// @obligation AC-59
void test('UE-03 AC-3 AC-59: calls pairs appear once and name environments of the policy', () => {
  const calls = (pairs: Json[]): Json => ({ ...example, calls: pairs })
  const pair = {
    caller_environment: 'staging',
    callee_environment: 'bank-sandbox',
    caller_key: callerKey,
    entries: ['x'],
  }
  assert.ok(checkTrustPolicy(calls([pair])).ok)
  assert.ok(checkTrustPolicy(calls([{ ...pair, caller_environment: 'production' }])).ok)
  assert.deepEqual(
    policyRuleProblems(calls([pair, { ...pair, entries: ['y'] }])).map((one) => one.code),
    ['policy-calls-duplicate'],
  )
  assert.deepEqual(
    policyRuleProblems(calls([{ ...pair, callee_environment: 'qa' }])).map((one) => [
      one.code,
      one.path,
    ]),
    [['policy-calls-unknown-environment', '/calls/0/callee_environment']],
  )
  assert.equal(checkTrustPolicy(calls([{ ...pair, caller_environment: 'qa' }])).ok, false)
  assert.equal(checkTrustPolicy(calls([{ ...pair, entries: [] }])).ok, false)
  assert.equal(checkTrustPolicy(calls(Array.from({ length: 65 }, () => pair))).ok, false)
  assert.deepEqual(policyRuleProblems(example), [])
})

// @obligation UE-03
// @obligation AC-3
void test('UE-03 AC-3: a policy with limits, calls and ULID persons passes, and a person is never an email', () => {
  const full = read('conformance/trust-policy/pass/limits-and-calls.json')
  assert.ok(checkTrustPolicy(full).ok)
  for (const key of full.keys as Json[])
    assert.match(String(key.person), /^[0-9A-HJKMNP-TV-Z]{26}$/)
  const keys = (full.keys as Json[]).map((key, at) =>
    at === 0 ? { ...key, person: 'qa.lead@acme-shop.com' } : key,
  )
  assert.equal(checkTrustPolicy({ ...full, keys }).ok, false)
  const schema = read('schema/trust-policy.json')
  assert.match(JSON.stringify(schema), /random Baori person id/, 'keys[].person is described')
})

// @obligation UE-03
void test('UE-03: each calls entry carries the calling guard key, base64 DER, and a reader keeps it required', () => {
  const full = read('conformance/trust-policy/pass/limits-and-calls.json')
  const calls = full.calls as Json[]
  for (const call of calls) {
    const der = Buffer.from(String(call.caller_key), 'base64')
    assert.equal(der.toString('base64'), call.caller_key, 'the key is plain base64')
    assert.equal(der[0], 0x30, 'the key is a DER SubjectPublicKeyInfo sequence')
  }
  const without = calls.map((call) =>
    Object.fromEntries(Object.entries(call).filter(([name]) => name !== 'caller_key')),
  )
  assert.equal(checkTrustPolicy({ ...full, calls: without }).ok, false)
  assert.equal(readTrustPolicy({ ...full, calls: without }).ok, false)
  const notBase64 = calls.map((call) => ({ ...call, caller_key: 'not a key!' }))
  assert.equal(checkTrustPolicy({ ...full, calls: notBase64 }).ok, false)
})

const document: Json = read('conformance/people-document/pass/two-people.json')
const digestOf = (value: Json): string =>
  `sha256:${createHash('sha256').update(JSON.stringify(value)).digest('hex')}`

// @obligation UE-03
// @obligation AC-4
void test('UE-03 AC-4: a people document binds its project and environment inside the hashed bytes', () => {
  assert.ok(checkPeopleDocument(document).ok)
  assert.ok(readPeopleDocument(document).ok)
  const other = { ...document, environment: 'qa' }
  const otherProject = { ...document, project: 'P-01M8A2B3C4D5E6F7G8H9J0K1M3' }
  assert.ok(checkPeopleDocument(other).ok)
  assert.notEqual(digestOf(other), digestOf(document))
  assert.notEqual(digestOf(otherProject), digestOf(document))
  for (const field of ['project', 'environment', 'people', 'issued_at', 'contract_version']) {
    const { [field]: dropped, ...rest } = document
    assert.ok(dropped !== undefined)
    assert.equal(checkPeopleDocument(rest).ok, false, `${field} is required`)
  }
  assert.equal(checkPeopleDocument({ ...document, people: ['Ann Smith'] }).ok, false)
  const many = Array.from({ length: 101 }, (_, at) => `p${String(at)}@acme-shop.com`)
  assert.equal(checkPeopleDocument({ ...document, people: many }).ok, false)
  assert.equal(checkPeopleDocument({ ...document, names: ['Ann'] }).ok, false)
})
