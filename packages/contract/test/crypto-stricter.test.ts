// @obligation AC-59
// @obligation AC-77
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkStricter } from '../src/crypto/stricter.js'
import { loadCryptoSuite } from '../src/crypto/suite.js'
import type { CryptoSetting } from '../src/crypto/types.js'

const suite = loadCryptoSuite()
const weak = (setting: unknown) => checkStricter(setting as CryptoSetting, suite)

function refused(setting: unknown, path: string, words: RegExp): void {
  const result = weak(setting)
  assert.equal(result.ok, false)
  assert.equal(result.compiled, undefined)
  const found = result.refusals.filter((r) => r.path === path)
  assert.equal(found.length, 1)
  const [line] = found
  assert.match(line?.sentence ?? '', words)
  assert.ok(!(line?.sentence ?? '').includes('\n') && (line?.sentence ?? '').endsWith('.'))
  assert.notEqual(line?.allowed, '')
}

void test('AC-77 refuses a floor below the release floor, naming the line (AC-59)', () => {
  refused({ floor: '2026.11' }, 'crypto.floor', /lower than the release floor 2026\.12/u)
})
void test('AC-77 refuses a removed job', () => {
  refused({ jobs: { mac: '' } }, 'crypto.jobs.mac', /removes the mac job/u)
})
void test('AC-77 refuses an algorithm outside the suite', () => {
  refused({ jobs: { sealing: 'chacha20' } }, 'crypto.jobs.sealing', /outside the suite/u)
})
void test('AC-77 refuses the second long-lived lock turned off', () => {
  refused({ longLivedLocks: 1 }, 'crypto.longLivedLocks', /turns a long-lived lock off/u)
})
void test('AC-77 refuses a minTls below 1.3', () => {
  refused({ transit: { minTls: '1.2' } }, 'crypto.transit.minTls', /below 1\.3/u)
})
void test('AC-77 refuses a key exchange other than the suite', () => {
  refused({ transit: { keyExchange: 'x25519' } }, 'crypto.transit.keyExchange', /not the suite's/u)
})
void test('AC-77 refuses a key change period longer than the suite', () => {
  refused({ rotation: { serverKey: '120d' } }, 'crypto.rotation.serverKey', /longer than 90d/u)
})
void test('AC-77 refuses a stillAccepted entry added', () => {
  refused(
    { stillAccepted: [{ job: 'mac', algorithm: 'md5', endDate: '2030-01-01' }] },
    'crypto.stillAccepted',
    /stillAccepted entry/u,
  )
})
void test('AC-59 refuses a floor that is not a version', () => {
  refused({ floor: 'latest' }, 'crypto.floor', /must be a version such as 2026\.12/u)
  refused({ floor: 2027 }, 'crypto.floor', /must be a version/u)
})
void test('AC-77 refuses a job that is not a job of the suite', () => {
  refused({ jobs: { quantum: 'ml-kem' } }, 'crypto.jobs.quantum', /not a job of the suite/u)
})
void test('AC-77 refuses a key change period that is not days', () => {
  refused({ rotation: { memoryKey: 'monthly' } }, 'crypto.rotation.memoryKey', /must be days/u)
  refused({ rotation: { serverKey: 30 } }, 'crypto.rotation.serverKey', /must be days/u)
})
void test('AC-59 refuses an unknown line and a floor above the release', () => {
  refused({ lax: true }, 'crypto.lax', /not known/u)
  refused({ floor: '2027.06' }, 'crypto.floor', /above this release/u)
})
void test('AC-77 a stricter setting loads and compiles for plan.json', () => {
  const result = weak({
    floor: '2026.12',
    requestLocks: 2,
    longLivedLocks: 2,
    jobs: { mac: 'hmac-sha256' },
    transit: { minTls: '1.3', keyExchange: 'x25519-mlkem768' },
    rotation: { serverKey: '30d', memoryKey: '365d' },
    stillAccepted: [],
  })
  assert.equal(result.ok, true)
  assert.deepEqual(result.refusals, [])
  assert.deepEqual(result.compiled, {
    floor: '2026.12',
    requestLocks: 2,
    rotation: { serverKey: '30d', memoryKey: '365d' },
  })
  assert.equal(weak({}).ok, true)
})
