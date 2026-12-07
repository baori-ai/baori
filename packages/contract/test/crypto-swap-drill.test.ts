// @obligation AC-73
import assert from 'node:assert/strict'
import { createSecretKey, generateKeyPairSync, randomBytes } from 'node:crypto'
import { test } from 'node:test'

import { conformanceProblems } from '../src/crypto/drivers/conformance.js'
import {
  encodePublicKey,
  jobsFor,
  keyIdOf,
  localSigningKey,
  signDriver,
  register,
  registered,
} from '../src/crypto/registry.js'
import { loadCryptoSuite } from '../src/crypto/suite.js'
import type { CryptoSuite, KeyRecord, SecretKeyRef } from '../src/crypto/types.js'
import { drillDrivers, drillName } from './crypto/drill-driver.js'

for (const driver of drillDrivers) register(driver)

const original = loadCryptoSuite()
const bytes = (text: string): Uint8Array => new TextEncoder().encode(text)
const hex = (value: Uint8Array): string => Buffer.from(value).toString('hex')
const secret = (kid: string): SecretKeyRef => ({ kid, key: createSecretKey(randomBytes(32)) })
const context = bytes('tenant/memory/subject/field')
const payload = bytes('a long-lived record')
const keepUntil = '2099-12-31'

type Algorithms = Record<keyof typeof drillName, string>

/** A copy of the suite with one job switched to its drill driver, the old algorithms still accepted for reading. */
function switched(job: keyof typeof drillName): CryptoSuite {
  const copy: CryptoSuite = structuredClone(original)
  const old: Algorithms = {
    'signing.longLived': original.signing.longLived,
    'signing.request': original.signing.request,
    sealing: original.sealing.cipher,
    mac: original.mac,
    keyedDigest: original.keyedDigest,
    kdf: original.kdf,
    digest: original.digest,
  }
  const name = drillName[job]
  if (job === 'signing.longLived') copy.signing.longLived = name
  else if (job === 'signing.request') copy.signing.request = name
  else if (job === 'sealing') copy.sealing.cipher = name
  else copy[job] = name
  for (const alg of old[job].split('+')) {
    copy.stillAccepted.push({ job: job, algorithm: alg, endDate: keepUntil })
  }
  return copy
}

const record = (
  alg: KeyRecord['alg'],
  publicKey: Parameters<typeof encodePublicKey>[1],
): KeyRecord => ({
  kid: keyIdOf(alg, Buffer.from(encodePublicKey(alg, publicKey), 'base64url')),
  alg,
  pub: encodePublicKey(alg, publicKey),
  generation: 'g1',
  validFrom: '2026-12-01',
})

void test('AC-73 every Node drill driver passes the shared conformance harness', () => {
  for (const driver of drillDrivers) assert.deepEqual(conformanceProblems(driver), [])
  assert.ok(registered('swap-drill'))
})

for (const job of ['signing.longLived', 'signing.request'] as const) {
  void test(`AC-73 drill swap of ${job}: signatures made before still verify, and the swap is real`, async () => {
    const before = jobsFor(original)
    const algs = original.signing[job === 'signing.request' ? 'request' : 'longLived'].split('+')
    const made = await Promise.all(
      algs.map(async (alg) => {
        const pair = signDriver(alg).newKey()
        const key = localSigningKey(alg, pair.privateKey, 'g1')
        return {
          rec: record(alg as KeyRecord['alg'], pair.publicKey),
          sig: await before.signWith(job, key, payload),
        }
      }),
    )
    const during = jobsFor(switched(job))
    for (const { rec, sig } of made) during.verifyWith(job, rec, { payload, sig })

    const pair = generateKeyPairSync('ed25519')
    const key = localSigningKey(drillName[job], pair.privateKey, 'g2')
    const fresh = await during.signWith(job, key, payload)
    const freshRecord = {
      kid: key.kid,
      alg: drillName[job],
      pub: encodePublicKey(drillName[job], pair.publicKey),
      generation: 'g2',
      validFrom: '2026-12-01',
    } as unknown as KeyRecord
    during.verifyWith(job, freshRecord, { payload, sig: fresh })

    // Switched back: the original suite still reads the old data and refuses the drill's.
    for (const { rec, sig } of made) before.verifyWith(job, rec, { payload, sig })
    assert.throws(() => {
      before.verifyWith(job, freshRecord, { payload, sig: fresh })
    })
  })
}

void test('AC-73 drill swap of sealing: values sealed before still open, then the original suite opens them again', () => {
  const before = jobsFor(original)
  const keys = [secret('k1'), secret('k2')]
  const first = secret('k0')
  keys.push(first)
  const find = (kid: string): SecretKeyRef | undefined => keys.find((k) => k.kid === kid)
  const old = keys.map((k, n) => before.seal(k, bytes(`value ${String(n)}`), context))
  const oldOnes = Uint8Array.from(old[0] ?? [])

  const during = jobsFor(switched('sealing'))
  old.forEach((sealed, n) => {
    const opened = during.open(find, sealed, context)
    assert.equal(Buffer.from(opened.plaintext).toString(), `value ${String(n)}`)
    assert.equal(opened.stale, true)
  })
  const fresh = during.seal(first, bytes('made during'), context)
  assert.equal(fresh[3], 0xfe)
  assert.equal(Buffer.from(during.open(find, fresh, context).plaintext).toString(), 'made during')
  assert.equal(during.open(find, fresh, context).stale, false)

  // Without the stillAccepted entry the old value is refused: the entry is what keeps it readable.
  const closed = switched('sealing')
  closed.stillAccepted = closed.stillAccepted.filter((o) => o.job !== 'sealing')
  assert.throws(() => jobsFor(closed).open(find, oldOnes, context))

  // Switched back.
  old.forEach((sealed, n) => {
    const opened = before.open(find, sealed, context)
    assert.equal(Buffer.from(opened.plaintext).toString(), `value ${String(n)}`)
    assert.equal(opened.stale, false)
  })
  assert.throws(() => before.open(find, fresh, context))
})

for (const job of ['mac', 'keyedDigest'] as const) {
  void test(`AC-73 drill swap of ${job}: the value made before is made again after switching back`, () => {
    const before = jobsFor(original)
    const key = secret('s1')
    const made = before[job](key, payload)
    const during = jobsFor(switched(job))
    const other = during[job](key, payload)
    assert.notEqual(hex(other), hex(made))
    assert.equal(hex(during[job](key, payload)), hex(other))
    assert.equal(hex(before[job](key, payload)), hex(made))
  })
}

void test('AC-73 drill swap of kdf: the keys made before are derived again after switching back', () => {
  const before = jobsFor(original)
  const key = secret('s1')
  const made = before.deriveKey(key, bytes('salt'), 'drill', 32)
  const during = jobsFor(switched('kdf'))
  const other = during.deriveKey(key, bytes('salt'), 'drill', 32)
  assert.notEqual(hex(other), hex(made))
  assert.equal(other.length, 32)
  assert.equal(hex(before.deriveKey(key, bytes('salt'), 'drill', 32)), hex(made))
})

void test('AC-73 drill swap of digest: the digest made before is made again after switching back', () => {
  const before = jobsFor(original)
  const made = before.digest(payload)
  const during = jobsFor(switched('digest'))
  assert.equal(during.digest(payload).length, 64)
  assert.notEqual(hex(during.digest(payload)), hex(made))
  assert.equal(hex(before.digest(payload)), hex(made))
})

void test('AC-73 a suite copy never changes the shipped suite', () => {
  for (const job of Object.keys(drillName) as (keyof typeof drillName)[]) switched(job)
  assert.deepEqual(loadCryptoSuite(), original)
  assert.equal(original.sealing.cipher, 'aes-256-gcm')
})
