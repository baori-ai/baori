import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { addPolicyKey, removePolicyKey } from '../src/index.ts'

const fixture = JSON.parse(
  readFileSync(join(import.meta.dirname, 'fixtures', 'remove-limits.json'), 'utf8'),
) as { previous_policy: string }
const current = JSON.parse(fixture.previous_policy) as TrustPolicy
/** The key at a place, which must exist. */
const keyAt = (index: number): TrustPolicy['keys'][number] => {
  const one = current.keys[index]
  if (one === undefined) throw new Error('missing fixture key')
  return one
}
const bytes = Buffer.from(fixture.previous_policy)
const issuedAt = new Date('2026-12-01T10:00:00.123Z')
const newKey: TrustPolicy['keys'][number] = {
  ...keyAt(0),
  key_id: `sha256:${'ab'.repeat(32)}`,
  label: 'New laptop',
}

/** Everything but the keys and the fields every change moves. */
const rest = (policy: TrustPolicy): unknown => {
  const one = structuredClone(policy) as Partial<TrustPolicy>
  delete one.keys
  delete one.sequence
  delete one.previous
  delete one.created_at
  return one
}

// @obligation AC-30
// @obligation EA-30
void test('AC-30: adding a key gives one more key and keeps every other field byte-equal', () => {
  const next = addPolicyKey(current, { key: newKey, issuedAt, previousBytes: bytes })
  assert.equal(next.keys.length, current.keys.length + 1)
  assert.deepEqual(next.keys.at(-1), newKey)
  assert.equal(next.sequence, current.sequence + 1)
  assert.equal(next.previous, digestOf(bytes))
  assert.equal(next.created_at, '2026-12-01T10:00:00Z')
  assert.equal(checkTrustPolicy(next).ok, true)
  assert.equal(JSON.stringify(rest(next)), JSON.stringify(rest(current)))
  assert.equal(JSON.stringify(next.environments), JSON.stringify(current.environments))
  assert.equal(current.keys.length, 3)
})

// @obligation AC-30
// @obligation EA-30
void test('AC-30: without the exact bytes the digest is of the compact JSON text', () => {
  const next = addPolicyKey(current, { key: newKey, issuedAt })
  assert.equal(next.previous, digestOf(Buffer.from(JSON.stringify(current))))
})

// @obligation AC-31
// @obligation EA-31
void test('AC-31: removing a key drops only that key and keeps every other field', () => {
  const gone = keyAt(1).key_id
  const next = removePolicyKey(current, { keyId: gone, issuedAt, previousBytes: bytes })
  assert.deepEqual(
    next.keys.map((one) => one.key_id),
    current.keys.filter((one) => one.key_id !== gone).map((one) => one.key_id),
  )
  assert.equal(next.sequence, current.sequence + 1)
  assert.equal(next.previous, digestOf(bytes))
  assert.equal(checkTrustPolicy(next).ok, true)
  assert.equal(JSON.stringify(rest(next)), JSON.stringify(rest(current)))
})

// @obligation AC-32
// @obligation EA-32
void test('AC-32: a key already there, a key not there and the last key are each refused with a sentence', () => {
  const first = keyAt(0).key_id
  assert.throws(
    () => addPolicyKey(current, { key: { ...newKey, key_id: first }, issuedAt }),
    /already in this trust policy/u,
  )
  assert.throws(
    () => removePolicyKey(current, { keyId: newKey.key_id, issuedAt }),
    /is not in this trust policy/u,
  )
  const single = { ...structuredClone(current), keys: [keyAt(0)] } as TrustPolicy
  assert.throws(
    () => removePolicyKey(single, { keyId: first, issuedAt }),
    /is the last key in this trust policy/u,
  )
})

// @obligation AC-33
// @obligation EA-33
void test('AC-33: the next policy is unsigned, no helper takes a signing key, and a contract failure is thrown', () => {
  const next = addPolicyKey(current, { key: newKey, issuedAt })
  assert.ok(!('signature' in next))
  assert.equal(addPolicyKey.length, 2)
  assert.equal(removePolicyKey.length, 2)
  assert.throws(
    () => addPolicyKey(current, { key: { ...newKey, algorithm: 'nope' as never }, issuedAt }),
    /does not match the contract/u,
  )
})
