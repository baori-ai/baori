// @obligation AC-14 AC-15 AC-35
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createECDH, createHash, createPrivateKey, createPublicKey } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  configVersionPayloadType,
  previousDigestOf,
  signConfigVersion,
  verifyConfigVersion,
  type ConfigVersionSigned,
} from '../src/settings/config-signing.js'
import {
  dsseBundleOf,
  keySigner,
  pae,
  signEnvelopeWith,
  type Envelope,
  type PublicKeyRef,
  type Signer,
} from '../src/signing/index.js'

/** A P-256 key from a fixed, obviously fake scalar, so every run signs with the same key and no key file exists. */
function fixedKey(fill: number, keyid: string): { signer: Signer; trusted: PublicKeyRef } {
  const ecdh = createECDH('prime256v1')
  const d = Buffer.alloc(32, fill)
  ecdh.setPrivateKey(d)
  const point = ecdh.getPublicKey()
  const jwk = {
    kty: 'EC',
    crv: 'P-256',
    d: d.toString('base64url'),
    x: point.subarray(1, 33).toString('base64url'),
    y: point.subarray(33).toString('base64url'),
  }
  const privateKey = createPrivateKey({ key: jwk, format: 'jwk' })
  const publicKeyPem = createPublicKey(privateKey).export({ type: 'spki', format: 'pem' })
  return {
    signer: keySigner({ keyid, scheme: 'ecdsa-p256-sha256', privateKey }),
    trusted: { keyid, scheme: 'ecdsa-p256-sha256', publicKeyPem },
  }
}

const owner = fixedKey(0x11, 'config-test-key')
const stranger = fixedKey(0x22, 'stranger-test-key')
const keys = [owner.trusted]

const first = JSON.parse(
  readFileSync(new URL('../examples/config-version/first-version.json', import.meta.url), 'utf8'),
) as Record<string, unknown>

const signedOk = (result: ConfigVersionSigned): { envelope: Envelope; bytes: Uint8Array } => {
  if (!result.ok) throw new Error(result.sentence)
  return result
}

const countingSigner = (): Signer & { calls: number } => {
  const counted = {
    ...owner.signer,
    calls: 0,
    sign: (bytes: Uint8Array) => {
      counted.calls += 1
      return owner.signer.sign(bytes)
    },
  }
  return counted
}

void test('AC-14: a checked config version is signed over its exact bytes under the config-version payload type', async () => {
  const { envelope, bytes } = signedOk(await signConfigVersion(first, [owner.signer]))
  assert.equal(envelope.payloadType, configVersionPayloadType)
  assert.equal(envelope.payloadType, 'application/vnd.baori.config-version.v1+json')
  assert.deepEqual(Buffer.from(envelope.payload, 'base64'), Buffer.from(bytes))
  assert.equal(new TextDecoder().decode(bytes), JSON.stringify(first))
  assert.deepEqual(
    envelope.signatures.map((one) => one.keyid),
    ['config-test-key'],
  )
})

void test('AC-14: a config version the check refuses is refused with its code and sentence before any signer runs', async () => {
  const signer = countingSigner()
  const result = await signConfigVersion({ ...first, sequence: 0 }, [signer])
  assert.equal(result.ok, false)
  assert.equal(result.code, 'config-sequence')
  assert.equal(
    result.sentence,
    'sequence is 0. Start at 1 and add one for each new config version.',
  )
  assert.equal(signer.calls, 0)
})

void test('AC-14: something that is not a config version at all is refused with settings-shape before signing', async () => {
  const signer = countingSigner()
  for (const value of [undefined, 'a config version', { ...first, class: 'narrowing' }]) {
    const result = await signConfigVersion(value, [signer])
    assert.equal(result.ok, false)
    assert.match(result.code, /^(settings-shape|config-computed-field)$/u)
    assert.match(result.sentence, /\.$/u)
  }
  assert.equal(signer.calls, 0)
})

void test('AC-15: a signed config version verifies and returns the document read from the exact signed bytes', async () => {
  const { envelope, bytes } = signedOk(await signConfigVersion(first, [owner.signer]))
  for (const input of [
    envelope,
    JSON.stringify(envelope),
    new TextEncoder().encode(JSON.stringify(envelope)),
  ]) {
    const verified = await verifyConfigVersion(input, keys)
    assert.equal(verified.ok, true)
    assert.deepEqual(verified.value, first)
    assert.deepEqual(verified.bytes, bytes)
    assert.equal(verified.keyid, 'config-test-key')
  }
})

void test('AC-15: a config version in a Sigstore bundle with the key hint verifies as a release bundle does', async () => {
  const { envelope } = signedOk(await signConfigVersion(first, [owner.signer]))
  const bundle = dsseBundleOf(envelope, owner.signer.keyid)
  const verified = await verifyConfigVersion(bundle, keys)
  assert.equal(verified.ok ? verified.value.config_id : verified.code, first.config_id)
  const empty = JSON.stringify({ mediaType: 'application/vnd.dev.sigstore.bundle.v0.3+json' })
  const refused = await verifyConfigVersion(empty, keys)
  assert.equal(refused.ok ? 'accepted' : refused.code, 'malformed-envelope')
})

void test('AC-15: a release envelope is refused with wrong-payload-type and a sentence', async () => {
  const release = await signEnvelopeWith(
    'application/vnd.baori.release.v1+json',
    new TextEncoder().encode(JSON.stringify(first)),
    [owner.signer],
  )
  const verified = await verifyConfigVersion(release, keys)
  assert.equal(verified.ok ? 'accepted' : verified.code, 'wrong-payload-type')
  assert.match(verified.ok ? '' : verified.sentence, /payload type/u)
})

void test('AC-15: changed payload bytes are refused with changed-bytes', async () => {
  const { envelope } = signedOk(await signConfigVersion(first, [owner.signer]))
  const changed = { ...first, sequence: 2 }
  const tampered = { ...envelope, payload: Buffer.from(JSON.stringify(changed)).toString('base64') }
  const verified = await verifyConfigVersion(tampered, keys)
  assert.equal(verified.ok ? 'accepted' : verified.code, 'changed-bytes')
  assert.match(verified.ok ? '' : verified.sentence, /\.$/u)
})

void test('AC-15: a config version signed by a key outside the trusted keys is refused with wrong-key', async () => {
  const { envelope } = signedOk(await signConfigVersion(first, [stranger.signer]))
  const verified = await verifyConfigVersion(envelope, keys)
  assert.equal(verified.ok ? 'accepted' : verified.code, 'wrong-key')
  assert.match(verified.ok ? '' : verified.sentence, /trusted key/u)
})

void test('AC-15: a signed payload that fails config-version.json is refused with the reader code and sentence', async () => {
  const broken = { ...first }
  delete broken.config_id
  const envelope = await signEnvelopeWith(
    configVersionPayloadType,
    new TextEncoder().encode(JSON.stringify(broken)),
    [owner.signer],
  )
  const verified = await verifyConfigVersion(envelope, keys)
  assert.equal(verified.ok ? 'accepted' : verified.code, 'settings-shape')
  assert.match(verified.ok ? '' : verified.sentence, /config-version\.json\.$/u)
})

void test('AC-35: signing the same checked document twice gives identical payload and PAE bytes', async () => {
  const one = signedOk(await signConfigVersion(first, [owner.signer]))
  const two = signedOk(await signConfigVersion(JSON.parse(JSON.stringify(first)), [owner.signer]))
  assert.deepEqual(one.bytes, two.bytes)
  assert.equal(one.envelope.payload, two.envelope.payload)
  assert.deepEqual(
    pae(configVersionPayloadType, one.bytes),
    pae(configVersionPayloadType, two.bytes),
  )
  assert.equal(first.created_at, '2026-12-03T09:00:00Z')
  for (const signed of [one, two])
    assert.equal((await verifyConfigVersion(signed.envelope, keys)).ok, true)
})

void test('AC-15: previous is the SHA-256 of the previous signed payload bytes and chains the next version', async () => {
  const { envelope, bytes } = signedOk(await signConfigVersion(first, [owner.signer]))
  const expected = `sha256:${createHash('sha256').update(bytes).digest('hex')}`
  assert.equal(previousDigestOf(envelope), expected)
  assert.equal(previousDigestOf(bytes), expected)
  assert.match(expected, /^sha256:[0-9a-f]{64}$/u)
  const next = {
    ...first,
    config_id: '01M8XC0000000000000000000B',
    sequence: 2,
    previous: previousDigestOf(envelope),
  }
  const verified = await verifyConfigVersion(
    signedOk(await signConfigVersion(next, [owner.signer])).envelope,
    keys,
  )
  assert.equal(verified.ok ? verified.value.previous : verified.code, expected)
  assert.throws(() => previousDigestOf({ ...envelope, payload: 'not base64!' }), /standard base64/u)
})

void test('AC-15: the config signing module loads no Sigstore code, so the package root stays free of it', () => {
  const target = fileURLToPath(new URL('../src/settings/config-signing.ts', import.meta.url))
  const script = `import { createRequire } from 'node:module'; await import(${JSON.stringify(target)}); const r = createRequire(import.meta.url); console.log(Object.keys(r.cache).some((k) => k.includes('@sigstore')))`
  const out = execFileSync(
    process.execPath,
    ['--import', 'tsx', '--input-type=module', '-e', script],
    { encoding: 'utf8', env: { ...process.env, NODE_OPTIONS: '' } },
  )
  assert.equal(out.trim(), 'false')
})
