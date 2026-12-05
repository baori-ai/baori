import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkTrustPolicy, type TrustPolicy } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { removePlanLimits } from '../src/index.ts'

interface Fixture {
  readonly issued_at: string
  readonly previous_policy: string
  readonly previous_digest: string
  readonly next_policy: string
}

const fixture = JSON.parse(
  readFileSync(join(import.meta.dirname, 'fixtures', 'remove-limits.json'), 'utf8'),
) as Fixture
const current = JSON.parse(fixture.previous_policy) as TrustPolicy
const bytes = Buffer.from(fixture.previous_policy)

void test('EF-13: removing plan limits gives the next policy without limits, previous the exact bytes digest', () => {
  assert.equal(digestOf(bytes), fixture.previous_digest)
  const next = removePlanLimits(current, {
    issuedAt: new Date(fixture.issued_at),
    previousBytes: bytes,
  })
  assert.ok(!('limits' in next))
  assert.equal(next.sequence, current.sequence + 1)
  assert.equal(next.previous, fixture.previous_digest)
  assert.equal(JSON.stringify(next), fixture.next_policy)
  assert.equal(checkTrustPolicy(next).ok, true)
  const rest = structuredClone(current) as Partial<TrustPolicy>
  const same = structuredClone(next) as Partial<TrustPolicy>
  for (const one of [rest, same]) {
    delete one.limits
    delete one.sequence
    delete one.previous
    delete one.created_at
  }
  assert.deepEqual(same, rest)
})

void test('EF-13: without the exact bytes the digest is of the compact JSON text', () => {
  const next = removePlanLimits(current, { issuedAt: new Date(fixture.issued_at) })
  assert.equal(next.previous, digestOf(Buffer.from(JSON.stringify(current))))
})

void test('EF-13: a policy without limits is refused with a sentence', () => {
  const none = structuredClone(current)
  delete none.limits
  assert.throws(
    () => removePlanLimits(none, { issuedAt: new Date(fixture.issued_at) }),
    /no plan limits, so there is nothing to remove/u,
  )
})
