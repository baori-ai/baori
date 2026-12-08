import assert from 'node:assert/strict'
import { createSecretKey, generateKeyPairSync, randomBytes } from 'node:crypto'
import { test } from 'node:test'

import { aes256Gcm } from '../src/crypto/drivers/aes-256-gcm.js'
import {
  conformance,
  conformanceProblems,
  type SignDriver,
} from '../src/crypto/drivers/conformance.js'
import { ecdsaP256 } from '../src/crypto/drivers/ecdsa-p256.js'
import { mlDsa65 } from '../src/crypto/drivers/ml-dsa-65.js'
import { keyId } from '../src/crypto/index.js'
import {
  decodePublicKey,
  driverOf,
  encodePublicKey,
  jobsFor,
  keyIdOf,
  localSigningKey,
  lookup,
  register,
  registered,
  sealDriverById,
} from '../src/crypto/registry.js'
import { CryptoRefusal, loadCryptoSuite, productionAlgorithms } from '../src/crypto/suite.js'
import type { CryptoSuite, KeyRecord, SecretKeyRef } from '../src/crypto/types.js'

const suite = loadCryptoSuite()
const jobs = jobsFor(suite)
const bytes = (text: string): Uint8Array => new TextEncoder().encode(text)
const hex = (value: Uint8Array): string => Buffer.from(value).toString('hex')
const secret = (kid: string, size = 32): SecretKeyRef => ({
  kid,
  key: createSecretKey(randomBytes(size)),
})
const refusal = (job: string, kid?: string) => (error: unknown) =>
  error instanceof CryptoRefusal && error.job === job && error.kid === kid

const built = [
  'ecdsa-p256-sha256',
  'ml-dsa-65',
  'aes-256-gcm',
  'hmac-sha256',
  'hkdf-sha256',
  'sha256',
]

function recordOf(alg: 'ecdsa-p256-sha256' | 'ml-dsa-65') {
  const driver = lookup(alg) as SignDriver
  const pair = driver.newKey()
  const pub = encodePublicKey(alg, pair.publicKey)
  const kid = keyIdOf(alg, Buffer.from(pub, 'base64url'))
  const record: KeyRecord = { kid, alg, pub, generation: 'g1', validFrom: '2026-12-01' }
  return { record, key: localSigningKey(alg, pair.privateKey, 'g1') }
}

// @obligation AC-8
void test('AC-8: every Node driver passes the shared harness: round trip, wrong key, tampered message, other algorithm', () => {
  for (const name of built) {
    const driver = lookup(name)
    assert.ok(driver !== undefined, `${name} is registered`)
    assert.deepEqual(conformanceProblems(driver), [], name)
    const cases = conformance(driver)
    const expected =
      driver.kind === 'digest'
        ? ['round trip', 'tampered message']
        : ['round trip', 'wrong key', 'tampered message', 'other algorithm']
    assert.deepEqual(Object.keys(cases), expected, `${name} runs every case it has a key for`)
  }
})

// @obligation AC-8
void test('AC-8: the harness catches a driver that accepts a wrong key, a tampered message or another algorithm', () => {
  const lax: SignDriver = { ...ecdsaP256, fits: () => true, verify: () => true }
  assert.deepEqual(conformanceProblems(lax), [
    'ecdsa-p256-sha256: wrong key',
    'ecdsa-p256-sha256: tampered message',
    'ecdsa-p256-sha256: other algorithm',
  ])
  const keyless = { ...aes256Gcm, fits: () => true, open: aes256Gcm.seal }
  assert.equal(conformance(keyless)['round trip'], false)
})

// @obligation AC-8
void test('AC-8: the registry holds the production drivers, refuses a second of a name or cipher id, and finds by cipher id', () => {
  for (const name of built) {
    assert.ok(registered(name) && productionAlgorithms.includes(name))
  }
  assert.equal(registered('swap-drill'), false)
  assert.throws(() => {
    register(ecdsaP256)
  }, /already registered/u)
  assert.throws(() => {
    register({ ...aes256Gcm, name: 'other-cipher' })
  }, /already registered/u)
  assert.equal(sealDriverById(0x01), aes256Gcm)
  assert.equal(sealDriverById(0xfe), undefined)
  assert.throws(() => driverOf('mac', 'sha256', 'mac'), refusal('mac'))
  assert.throws(() => driverOf('digest', undefined, 'digest'), refusal('digest'))
})

// @obligation AC-8
void test('AC-8: an ML-DSA-65 key travels as its raw 1952 bytes and is read back through JWK AKP', () => {
  const { record } = recordOf('ml-dsa-65')
  const raw = Buffer.from(record.pub, 'base64url')
  assert.equal(raw.length, 1952)
  assert.equal(record.kid, keyId('ml-dsa-65', raw))
  const key = decodePublicKey(record)
  assert.equal(key.asymmetricKeyType, 'ml-dsa-65')
  assert.equal(encodePublicKey('ml-dsa-65', key), record.pub)
  assert.throws(
    () => decodePublicKey({ ...record, pub: raw.subarray(1).toString('base64url') }),
    refusal('signing.longLived', record.kid),
  )
  const ecdsa = recordOf('ecdsa-p256-sha256').record
  assert.equal(Buffer.from(ecdsa.pub, 'base64url')[0], 0x30, 'ECDSA travels as SPKI DER')
  assert.throws(
    () => decodePublicKey({ ...ecdsa, alg: 'ml-dsa-65' }),
    refusal('signing.longLived', ecdsa.kid),
  )
  assert.throws(
    () => encodePublicKey('ml-dsa-65', generateKeyPairSync('ed25519').publicKey),
    refusal('signing.longLived'),
  )
  assert.throws(() => encodePublicKey('rsa', key), refusal('signing.longLived'))
  assert.throws(
    () => decodePublicKey({ ...ecdsa, alg: 'rsa' as 'ml-dsa-65' }),
    refusal('signing.longLived'),
  )
  assert.throws(() => mlDsa65.sign(key, bytes('x')), /private key/u)
  assert.throws(
    () => ecdsaP256.sign(generateKeyPairSync('ec', { namedCurve: 'P-256' }).publicKey, bytes('x')),
    /private key/u,
  )
})

// @obligation AC-8
void test('AC-8: a request signature round trips and refuses a wrong key, a tampered message and an ML-DSA key', async () => {
  const { record, key } = recordOf('ecdsa-p256-sha256')
  const payload = bytes('POST /v1/peer')
  const sig = await jobs.signRequest(key, payload)
  assert.equal(sig.keyid, record.kid)
  jobs.verifyRequest(record, payload, sig)
  const other = recordOf('ecdsa-p256-sha256')
  assert.throws(
    () => {
      jobs.verifyRequest(other.record, payload, sig)
    },
    refusal('signing.request', other.record.kid),
  )
  assert.throws(
    () => {
      jobs.verifyRequest({ ...record, pub: other.record.pub }, payload, sig)
    },
    refusal('signing.request', record.kid),
  )
  assert.throws(
    () => {
      jobs.verifyRequest(record, bytes('POST /v1/peers'), sig)
    },
    refusal('signing.request', record.kid),
  )
  assert.throws(
    () => {
      jobs.verifyRequest(record, payload, { ...sig, sig: `${sig.sig} ` })
    },
    refusal('signing.request', record.kid),
  )
  const pq = recordOf('ml-dsa-65')
  await assert.rejects(jobs.signRequest(pq.key, payload), refusal('signing.request', pq.key.kid))
  assert.throws(
    () => {
      jobs.verifyRequest(pq.record, payload, sig)
    },
    refusal('signing.request', pq.record.kid),
  )
})

// @obligation AC-8
void test('AC-8: each long-lived lock signs and verifies for its job', async () => {
  for (const alg of ['ecdsa-p256-sha256', 'ml-dsa-65'] as const) {
    const { record, key } = recordOf(alg)
    const sig = await jobs.signWith('signing.longLived', key, bytes('release root'))
    jobs.verifyWith('signing.longLived', record, { payload: bytes('release root'), sig })
    assert.throws(
      () => {
        jobs.verifyWith('signing.longLived', record, { payload: bytes('release ro0t'), sig })
      },
      refusal('signing.longLived', record.kid),
    )
  }
})

// @obligation AC-8
void test('AC-8: a sealed value carries the format 1 header and opens only with its key, header and context', () => {
  const ref = secret('s1:env-live')
  const context = bytes('tenant|memory|subject|field')
  const sealed = jobs.seal(ref, bytes('a value'), context)
  assert.equal(hex(sealed.subarray(0, 16)), 'b5530101 0b73313a656e762d6c697665'.replace(' ', ''))
  assert.equal(sealed.length, 16 + 12 + 7 + 16)
  const keys = (kid: string) => (kid === ref.kid ? ref : undefined)
  const opened = jobs.open(keys, sealed, context)
  assert.deepEqual(opened, {
    plaintext: bytes('a value'),
    legacy: false,
    cipherId: 1,
    kid: ref.kid,
    stale: false,
  })
  const wrong = secret(ref.kid)
  assert.throws(() => jobs.open(() => wrong, sealed, context), refusal('sealing', ref.kid))
  assert.throws(
    () => jobs.open(keys, sealed, bytes('other|memory|subject|field')),
    refusal('sealing', ref.kid),
  )
  const tampered = new Uint8Array(sealed)
  tampered[20] = (tampered[20] ?? 0) ^ 1
  assert.throws(() => jobs.open(keys, tampered, context), refusal('sealing', ref.kid))
  const otherCipher = new Uint8Array(sealed)
  otherCipher[3] = 0xfe
  assert.throws(() => jobs.open(keys, otherCipher, context), refusal('sealing', ref.kid))
  assert.throws(() => jobs.open(() => undefined, sealed, context), refusal('sealing', ref.kid))
  assert.throws(() => jobs.open(keys, sealed.subarray(12), context), refusal('sealing'))
  assert.throws(() => jobs.open(keys, sealed.subarray(0, 4), context), refusal('sealing'))
  assert.throws(
    () => jobs.seal(secret('s1:short', 16), bytes('a'), context),
    refusal('sealing', 's1:short'),
  )
  assert.throws(
    () => jobs.seal(secret('a key id with spaces'), bytes('a'), context),
    refusal('sealing'),
  )
  assert.throws(() => jobs.seal(secret('x'.repeat(33)), bytes('a'), context), refusal('sealing'))
})

// @obligation AC-8
void test('AC-8: the stamps, key splitting and digest give the published test vectors', () => {
  const rfc4231 = { kid: 'raw', key: createSecretKey(Buffer.alloc(20, 0x0b)) }
  const stamp = 'b0344c61d8db38535ca8afceaf0bf12b881dc200c9833da726e9376c2e32cff7'
  assert.equal(hex(jobs.mac(rfc4231, bytes('Hi There'))), stamp)
  assert.equal(hex(jobs.keyedDigest(rfc4231, bytes('Hi There'))), stamp)
  const ikm = { kid: 'raw', key: createSecretKey(Buffer.alloc(22, 0x0b)) }
  const salt = new Uint8Array()
  const info = ''
  assert.equal(
    hex(jobs.deriveKey(ikm, salt, info, 42)),
    '8da4e775a563c18f715f802a063c5a31b8a11f5c5ee1879ec3454e5f3c738d2d9d201395faa4b61a96c8',
  )
  assert.throws(() => jobs.deriveKey(ikm, salt, info, 0), refusal('kdf', 'raw'))
  assert.throws(() => jobs.deriveKey(ikm, salt, info, 255 * 32 + 1), refusal('kdf', 'raw'))
  const notSecret = { kid: 'k1:pair', key: generateKeyPairSync('ed25519').privateKey }
  assert.throws(() => jobs.mac(notSecret, bytes('m')), refusal('mac', 'k1:pair'))
  assert.throws(() => jobs.deriveKey(notSecret, salt, info, 32), refusal('kdf', 'k1:pair'))
  assert.equal(
    hex(jobs.digest(bytes('abc'))),
    'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad',
  )
})

// @obligation AC-8
void test('AC-8: a job follows the suite, takes an in-date stillAccepted algorithm, and refuses a suite naming no driver', async () => {
  const older: CryptoSuite = {
    ...suite,
    signing: { ...suite.signing, request: 'ml-dsa-65' },
    stillAccepted: [
      { job: 'signing.request', algorithm: 'ecdsa-p256-sha256', endDate: '2999-12-31' },
    ],
  }
  const { record, key } = recordOf('ecdsa-p256-sha256')
  const sig = await jobs.signRequest(key, bytes('m'))
  jobsFor(older).verifyRequest(record, bytes('m'), sig)
  await assert.rejects(
    jobsFor(older).signRequest(key, bytes('m')),
    refusal('signing.request', key.kid),
  )
  const past = {
    ...older,
    stillAccepted: [
      { job: 'signing.request' as const, algorithm: 'ecdsa-p256-sha256', endDate: '2000-01-01' },
    ],
  }
  assert.throws(
    () => {
      jobsFor(past).verifyRequest(record, bytes('m'), sig)
    },
    refusal('signing.request', record.kid),
  )
  const unknown = jobsFor({ ...suite, digest: 'md5', sealing: { cipher: 'swap-drill' } })
  assert.throws(() => unknown.digest(bytes('m')), refusal('digest'))
  assert.throws(() => unknown.seal(secret('s1:a'), bytes('m'), bytes('c')), refusal('sealing'))
  const ref = secret('s1:a')
  const sealed = jobs.seal(ref, bytes('m'), bytes('c'))
  assert.throws(() => unknown.open(() => ref, sealed, bytes('c')), refusal('sealing', 's1:a'))
})
