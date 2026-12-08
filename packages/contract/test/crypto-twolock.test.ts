// @obligation AC-28
import assert from 'node:assert/strict'
import { createPrivateKey, createSecretKey, timingSafeEqual } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { jobsFor } from '../src/crypto/jobs.js'
import { CryptoRefusal, compareVersions, loadCryptoSuite } from '../src/crypto/suite.js'
import {
  keyRecordOf,
  lockSigningKey,
  newLockKey,
  shippedTwoLock,
  twoLockFor,
} from '../src/crypto/twolock.js'
import type { CryptoSuite, KeyRecord, Signature } from '../src/crypto/types.js'
import { pae } from '../src/signing/dsse.js'
import {
  lockSigner,
  signEnvelopeWith,
  signLongLivedEnvelope,
  verifyLongLivedEnvelope,
} from '../src/signing/signer.js'

const suite = loadCryptoSuite()
const jobs = jobsFor(suite)
const conformance = new URL('../conformance/', import.meta.url)
const read = (path: string): unknown => JSON.parse(readFileSync(new URL(path, conformance), 'utf8'))
const bytes = (text: string): Uint8Array => new TextEncoder().encode(text)
const fromB64 = (text: string): Uint8Array => new Uint8Array(Buffer.from(text, 'base64'))
const refused = (error: unknown): boolean =>
  error instanceof CryptoRefusal && error.job === 'signing.longLived'
const E = 'ecdsa-p256-sha256'
const M = 'ml-dsa-65'
const RELEASE = 'application/vnd.baori.release.v1+json'

interface TwoLockKit {
  keys: KeyRecord[]
  cases: {
    name: string
    want: 'pass' | 'refused'
    generation?: string
    now: string
    envelope: { payloadType: string; payload: string; signatures: Signature[] }
  }[]
  requests: { name: string; kid: string; payload: string; sig: Signature; want: string }[]
}

const generation = (id: string) => {
  const keys = [E, M].map((alg) => ({ alg, key: newLockKey(alg) }))
  const dates = { generation: id, validFrom: '2026-01-01T00:00:00Z' }
  return {
    keys: keys.map(({ alg, key }) => lockSigningKey(alg, key, id)),
    records: keys.map(({ alg, key }) => keyRecordOf(alg, key, dates)),
  }
}

void test('AC-28: the Node runner gives every two-lock case its verdict', () => {
  const kit = read('signing/two-locks/cases.json') as TwoLockKit
  assert.ok(kit.cases.length >= 12)
  const rule = twoLockFor(suite)
  for (const one of kit.cases) {
    const payload = pae(one.envelope.payloadType, fromB64(one.envelope.payload))
    const check = { keys: kit.keys, payload, sigs: one.envelope.signatures, now: new Date(one.now) }
    if (one.want === 'refused') {
      assert.throws(() => rule.verify(check), refused, one.name)
    } else {
      assert.deepEqual(rule.verify(check), { generation: one.generation }, one.name)
    }
  }
})

void test('AC-28: request signatures stay one ECDSA P-256 lock in the kit', () => {
  const kit = read('signing/two-locks/cases.json') as TwoLockKit
  for (const one of kit.requests) {
    const record = kit.keys.find((key) => key.kid === one.kid)
    assert.ok(record !== undefined, one.name)
    const verify = () => {
      jobs.verifyRequest(record, fromB64(one.payload), one.sig)
    }
    if (one.want === 'pass') verify()
    else assert.throws(verify, CryptoRefusal, one.name)
  }
})

void test('AC-28: a long-lived signer makes both locks, and both must pass', async () => {
  const g = generation('g9')
  const payload = bytes('{"release":"1.2.3"}')
  const envelope = await signLongLivedEnvelope(RELEASE, payload, g.keys)
  assert.deepEqual(
    envelope.signatures.map((sig) => sig.keyid),
    g.records.map((record) => record.kid),
  )
  const mlDsa = Buffer.from(envelope.signatures[1]?.sig ?? '', 'base64')
  assert.equal(mlDsa.length, 3309, 'an ML-DSA-65 signature is 3309 bytes (NFR-2)')
  const verified = verifyLongLivedEnvelope(envelope, g.records)
  assert.equal(verified.generation, 'g9')
  assert.deepEqual(verified.payload, payload)
  const oneLock = { ...envelope, signatures: envelope.signatures.slice(0, 1) }
  assert.throws(() => verifyLongLivedEnvelope(oneLock, g.records, new Date()), refused)
  const viaSigners = await signEnvelopeWith(RELEASE, payload, g.keys.map(lockSigner))
  assert.equal(verifyLongLivedEnvelope(viaSigners, g.records).generation, 'g9')
  assert.deepEqual(
    g.keys.map((key) => lockSigner(key).scheme),
    [E, M],
  )
})

void test('AC-28: signing refuses a generation missing a lock, mixed or with another algorithm', async () => {
  const [a, b] = [generation('ga'), generation('gb')]
  const payload = bytes('x')
  const { signLongLived } = shippedTwoLock()
  const [ecdsa, mlDsa] = a.keys
  assert.ok(ecdsa !== undefined && mlDsa !== undefined)
  await assert.rejects(signLongLived([ecdsa], payload), refused)
  await assert.rejects(signLongLived([ecdsa, ecdsa, mlDsa], payload), refused)
  await assert.rejects(signLongLived([ecdsa, b.keys[1] ?? mlDsa], payload), refused)
  const other = { ...ecdsa, alg: 'ed25519' }
  await assert.rejects(signLongLived([ecdsa, mlDsa, other], payload), refused)
  assert.throws(() => newLockKey('ed25519'), refused)
  assert.throws(() => lockSigner(other), /ecdsa-p256-sha256 or ml-dsa-65/u)
  assert.equal((await signLongLived(a.keys, payload)).length, 2)
})

void test('AC-28: verify refuses two records with one key id and leaves stillAccepted locks uncounted', async () => {
  const g = generation('g1')
  const payload = bytes('y')
  const sigs = await shippedTwoLock().signLongLived(g.keys, payload)
  const twice = [...g.records, ...g.records]
  assert.throws(() => shippedTwoLock().verify({ keys: twice, payload, sigs }), refused)
  const mlOnly: CryptoSuite = {
    ...suite,
    signing: { ...suite.signing, longLived: M },
    stillAccepted: [{ job: 'signing.longLived', algorithm: E, endDate: '2999-12-31' }],
  }
  assert.deepEqual(twoLockFor(mlOnly).verify({ keys: g.records, payload, sigs }), {
    generation: 'g1',
  })
  const ecdsaOnly = sigs.filter((sig) => sig.keyid === g.records[0]?.kid)
  const check = { keys: g.records, payload, sigs: ecdsaOnly }
  assert.throws(() => twoLockFor(mlOnly).verify(check), refused)
})

interface WireSig {
  body_hash: string
  issued: number
  nonce: string
  method: string
  path: string
  suite?: string
  kid: string
  value: string
}
interface RequestKit {
  suite: string
  floor: string
  keys: KeyRecord[]
  cases: {
    name: string
    want: string
    reason?: string
    agreed?: string
    now: number
    body: string
    header: string
  }[]
}

const VERSION = /^\d{4}\.(0?[1-9]|1[0-2])$/u
const belowFloor = (theirs: string | undefined, floor: string): boolean =>
  theirs === undefined || !VERSION.test(theirs) || compareVersions(theirs, floor) < 0
const hex = (value: Uint8Array): string => Buffer.from(value).toString('hex')

/** The Node check of one signed-request vector, in the FR-51 order: version, key, body, clock, signature. */
function checkRequest(kit: RequestKit, one: RequestKit['cases'][number]): string {
  const sig = JSON.parse(one.header) as WireSig
  if (belowFloor(sig.suite, kit.floor)) return 'below-floor'
  const record = kit.keys.find((key) => key.kid === sig.kid)
  if (record === undefined) return 'unknown-key'
  if (sig.body_hash !== hex(jobs.digest(bytes(one.body)))) return 'body'
  if (Math.abs(one.now - sig.issued) > 60) return 'clock'
  const fields = [sig.method, sig.path, sig.body_hash, String(sig.issued), sig.nonce]
  const signed = [...fields, `suite:${sig.suite ?? ''}`, `kid:${sig.kid}`].join('\n')
  try {
    jobs.verifyRequest(record, bytes(signed), { keyid: sig.kid, sig: sig.value })
  } catch {
    return 'signature'
  }
  return compareVersions(sig.suite ?? '', kit.suite) < 0 ? (sig.suite ?? '') : kit.suite
}

void test('AC-28: the signed-request vectors (AC-75 input) verify in Node with suite and key id signed', () => {
  const kit = read('signed-request/cases.json') as RequestKit
  assert.equal(kit.suite, suite.suite)
  for (const one of kit.cases) {
    const got = checkRequest(kit, one)
    assert.equal(got, one.want === 'pass' ? one.agreed : one.reason, one.name)
  }
  assert.ok(
    kit.cases.some((one) => one.reason === 'below-floor' && !one.header.includes('"suite"')),
  )
})

interface EnrolKit {
  floor: string
  cases: {
    name: string
    want: string
    reason?: string
    secret_text: string
    request: { public_key: string; suite?: string; proof: string }
  }[]
}

void test('AC-28: the enrolment vectors (AC-75 input) cover the suite with the proof', () => {
  const kit = read('signing/enrol/cases.json') as EnrolKit
  for (const one of kit.cases) {
    const { request } = one
    let got = 'pass'
    if (belowFloor(request.suite, kit.floor)) got = 'below-floor'
    else {
      const input = Buffer.concat([
        Buffer.from(request.public_key, 'base64'),
        bytes(`\n${request.suite ?? ''}`),
      ])
      const ref = { kid: 'enrol', key: createSecretKey(Buffer.from(one.secret_text)) }
      const want = jobs.mac(ref, input)
      const sent = fromB64(request.proof)
      if (sent.length !== want.length || !timingSafeEqual(sent, want)) got = 'proof'
    }
    assert.equal(got, one.want === 'pass' ? 'pass' : one.reason, one.name)
  }
})

void test('AC-28: the kit test keys hold both locks and match the published records', () => {
  const { pkcs8: stored } = read('signing/test-keys.json') as { pkcs8: Record<string, string> }
  const kit = read('signing/two-locks/cases.json') as TwoLockKit
  for (const name of ['g2-ecdsa', 'g2-mldsa']) {
    const der = stored[name]
    assert.ok(der !== undefined, name)
    const key = createPrivateKey({ key: Buffer.from(der, 'base64'), format: 'der', type: 'pkcs8' })
    const alg = name.endsWith('mldsa') ? M : E
    const record = keyRecordOf(alg, key, { generation: 'g2', validFrom: '2026-07-01T00:00:00Z' })
    assert.ok(
      kit.keys.some((one) => one.kid === record.kid && one.pub === record.pub),
      name,
    )
  }
})
