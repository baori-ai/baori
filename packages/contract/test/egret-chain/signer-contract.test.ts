import assert from 'node:assert/strict'
import { createPublicKey, generateKeyPairSync, type KeyObject } from 'node:crypto'
import { test } from 'node:test'

import {
  dsseBundleOf,
  envelopeOfBundle,
  keySigner,
  pae,
  schemeOfAlgorithm,
  signEnvelopeWith,
  verifyEnvelope,
  type PayloadType,
  type Signer,
  type SigningKey,
  type Verified,
} from '../../src/signing/index.js'

const TYPE: PayloadType = 'application/vnd.baori.approval-statement.v1+json'
const payload = new TextEncoder().encode('{"doc_type":"baori.approval-statement"}')
const p256 = (): KeyObject => generateKeyPairSync('ec', { namedCurve: 'P-256' }).privateKey
const key = (keyid: string, privateKey = p256()): SigningKey => ({
  keyid,
  scheme: 'ecdsa-p256-sha256',
  privateKey,
})
const pem = (one: SigningKey): string =>
  createPublicKey(one.privateKey).export({ format: 'pem', type: 'spki' })
const trusted = (
  one: SigningKey,
): { keyid: string; scheme: 'ecdsa-p256-sha256'; publicKeyPem: string } => ({
  keyid: one.keyid,
  scheme: 'ecdsa-p256-sha256',
  publicKeyPem: pem(one),
})
const laptop = key('laptop-a')
const hardware = key('hardware-b')

// @obligation AC-34
void test('AC-34: a two-signer envelope carries one signature per signer and verifies under either key', async () => {
  const envelope = await signEnvelopeWith(TYPE, payload, [keySigner(laptop), keySigner(hardware)])
  assert.deepEqual(
    envelope.signatures.map((one) => one.keyid),
    ['laptop-a', 'hardware-b'],
  )
  for (const one of [laptop, hardware]) {
    const verified: Verified<unknown> = await verifyEnvelope(JSON.stringify(envelope), {
      payloadType: TYPE,
      keys: [trusted(one)],
    })
    assert.ok(verified.ok, one.keyid)
    assert.equal(verified.keyid, one.keyid)
  }
})

// @obligation AC-34
void test('AC-34: the bundle of a two-signer envelope round-trips to the same envelope and still verifies', async () => {
  const envelope = await signEnvelopeWith(TYPE, payload, [keySigner(laptop), keySigner(hardware)])
  const raw = dsseBundleOf(envelope, 'laptop-a')
  const bundle = JSON.parse(new TextDecoder().decode(raw)) as Record<string, unknown>
  assert.equal(bundle.mediaType, 'application/vnd.dev.sigstore.bundle.v0.3+json')
  assert.deepEqual(bundle.verificationMaterial, {
    publicKey: { hint: 'laptop-a' },
    timestampVerificationData: {},
  })
  const read = envelopeOfBundle(raw)
  assert.deepEqual(read, envelope)
  const verified = await verifyEnvelope(JSON.stringify(read), {
    payloadType: TYPE,
    keys: [trusted(hardware)],
  })
  assert.ok(verified.ok)
})

// @obligation AC-34
void test('AC-34: a Signer signs the exact PAE bytes and never sees a key file', async () => {
  const seen: Uint8Array[] = []
  const inner = keySigner(laptop)
  const recording: Signer = {
    ...inner,
    presence: true,
    sign: (bytes) => (seen.push(bytes), inner.sign(bytes)),
  }
  await signEnvelopeWith(TYPE, payload, [recording])
  assert.deepEqual(seen, [pae(TYPE, payload)])
  assert.equal(inner.presence, false)
  assert.equal(inner.scheme, 'ecdsa-p256-sha256')
})

// @obligation AC-34
void test('AC-34: signing refuses no signer, two signers with one key id and more than eight', async () => {
  await assert.rejects(signEnvelopeWith(TYPE, payload, []), /pass at least one Signer/)
  const twice = [keySigner(laptop), keySigner(laptop)]
  await assert.rejects(signEnvelopeWith(TYPE, payload, twice), /pass each key one time/)
  const nine = Array.from({ length: 9 }, (_, n) =>
    keySigner(key(`k${String(n)}`, laptop.privateKey)),
  )
  await assert.rejects(signEnvelopeWith(TYPE, payload, nine), /at most 8 signatures/)
})

// @obligation AC-34
void test('AC-34: a key signer takes P-256 or RSA PKCS1 and refuses RSA PSS with the fix', () => {
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 }).privateKey
  assert.equal(
    keySigner({ keyid: 'r', scheme: 'rsa-pkcs1v15-sha256', privateKey: rsa }).scheme,
    'rsa-pkcs1v15-sha256',
  )
  assert.throws(
    () => keySigner({ keyid: 'r', scheme: 'rsa-pss-sha256', privateKey: rsa }),
    /use a P-256 key or an RSA PKCS1 key/,
  )
})

const bytes = (value: unknown): Uint8Array => new TextEncoder().encode(JSON.stringify(value))

// @obligation AC-34
void test('AC-34: reading a bundle refuses anything but a v0.3 bundle with a key hint and a known envelope', async () => {
  const envelope = await signEnvelopeWith(TYPE, payload, [keySigner(laptop)])
  const good = JSON.parse(new TextDecoder().decode(dsseBundleOf(envelope, 'laptop-a'))) as Record<
    string,
    unknown
  >
  const dsse = good.dsseEnvelope as Record<string, unknown>
  const refused = [
    new TextEncoder().encode('not json'),
    new Uint8Array([0xff, 0xfe]),
    bytes([]),
    bytes({ ...good, mediaType: 'application/vnd.dev.sigstore.bundle.v0.2+json' }),
    bytes({ ...good, verificationMaterial: { certificate: { rawBytes: 'AAAA' } } }),
    bytes({ ...good, dsseEnvelope: { ...dsse, payloadType: 'text/plain' } }),
    bytes({ ...good, dsseEnvelope: { ...dsse, payload: 'not base64!' } }),
    bytes({ ...good, dsseEnvelope: { ...dsse, signatures: [] } }),
    bytes({ ...good, dsseEnvelope: { ...dsse, signatures: [{ keyid: 1, sig: 'AAAA' }] } }),
    bytes({ ...good, dsseEnvelope: { ...dsse, signatures: 'none' } }),
  ]
  for (const raw of refused)
    assert.throws(() => envelopeOfBundle(raw), /write it with dsseBundleOf/)
  const noKeyid = bytes({ ...good, dsseEnvelope: { ...dsse, signatures: [{ sig: 'AAAA' }] } })
  assert.equal(envelopeOfBundle(noKeyid).signatures[0]?.keyid, '')
  assert.throws(
    () => dsseBundleOf({ ...envelope, payload: 'not base64!' }, 'laptop-a'),
    /not standard base64/,
  )
})

// @obligation AC-34
void test('AC-34: one function maps a trust-policy algorithm label to a signature scheme', () => {
  assert.equal(schemeOfAlgorithm('ecdsa-p256-sha256'), 'ecdsa-p256-sha256')
  assert.equal(schemeOfAlgorithm('rsa-2048-pss-sha256'), 'rsa-pss-sha256')
  assert.equal(schemeOfAlgorithm('rsa-2048-pkcs1-sha256'), 'rsa-pkcs1v15-sha256')
  assert.equal(schemeOfAlgorithm('rsa-pkcs1v15-sha256'), undefined)
  assert.equal(schemeOfAlgorithm('toString'), undefined)
})
