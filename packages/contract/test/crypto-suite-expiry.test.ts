import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { accepts, expiredRead } from '../src/crypto/accepted.js'
import { CryptoRefusal, parseCryptoSuite, suiteProblems } from '../src/crypto/suite.js'
import type { CryptoSuite } from '../src/crypto/types.js'

const shipped = (): CryptoSuite =>
  JSON.parse(
    readFileSync(new URL('../crypto/crypto-suite.json', import.meta.url), 'utf8'),
  ) as CryptoSuite
const untagged = { job: 'sealing', algorithm: 'aes-256-gcm-untagged' } as const

// @obligation AC-3
void test('AC-3: a stillAccepted endDate in the past still loads, the entry is no longer accepted, and a read under it is refused with the job and date', () => {
  const past = '2027-07-01'
  assert.deepEqual(suiteProblems(shipped(), past), [])
  assert.doesNotThrow(() => parseCryptoSuite(JSON.stringify(shipped()), '2099-01-01'))
  assert.equal(accepts(shipped(), untagged, '2027-06-30'), true)
  assert.equal(accepts(shipped(), untagged, past), false)
  assert.equal(accepts(shipped(), { job: 'sealing', algorithm: 'aes-256-gcm' }, past), true)
  assert.equal(expiredRead(shipped(), untagged, '2027-06-30'), undefined)
  const refusal = expiredRead(shipped(), untagged, past)
  assert.ok(refusal instanceof CryptoRefusal)
  assert.match(refusal.message, /sealing.*2027-06-30/u)
})
