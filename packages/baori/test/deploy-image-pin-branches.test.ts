import assert from 'node:assert/strict'
import { generateKeyPairSync, sign } from 'node:crypto'
import { test } from 'node:test'

import { keyRecordOf, pae } from '@baori/contract/signing'

import type { DeploySeams } from '../src/cli/deploy/deploy-command.js'
import type { Steps } from '../src/cli/deploy/image/aws-steps.js'
import { checkedRuntime } from '../src/deploy/runtime-pin.js'
import { pinned } from '../src/cli/deploy/image/image-pin.js'

// @obligation AC-20 AC-23

const runtime = `sha256:${'a'.repeat(64)}`
const other = `sha256:${'b'.repeat(64)}`
const pin = `registry.example/baori/runtime@${runtime}`
const bundle = { image: pin, payload: 'ZmFrZQ==', signature: 'fake-signature' }

function stepsSaying(said: unknown): Steps {
  const seams: DeploySeams = {
    runDeploy: () =>
      Promise.resolve({
        code: 0,
        stdout: JSON.stringify({
          ok: true,
          step: 'print',
          code: '',
          message: '',
          recover: '',
          digest: '',
          ...(said as object),
        }),
        stderr: '',
      }),
  }
  return { seams, args: (more) => [...more], secrets: [] }
}

void test('AC-23: a pin that is not repository@sha256:<64 hex> is refused as unreadable', async () => {
  await assert.rejects(
    pinned(
      stepsSaying({ pin: 'registry.example/baori/runtime:latest' }),
      '',
      'BAORI_AWS_BASE_IMAGE',
    ),
    /the pin is not repository@sha256:<64 hex>/u,
  )
})

void test('AC-23: a step that prints no pin is refused as unreadable', async () => {
  await assert.rejects(
    pinned(stepsSaying({}), '', 'BAORI_AWS_BASE_IMAGE'),
    /the pin is not repository@sha256:<64 hex>/u,
  )
})

void test('AC-23: a pin without its release-signed bundle is refused', async () => {
  await assert.rejects(
    pinned(stepsSaying({ pin }), '', 'BAORI_AWS_BASE_IMAGE'),
    /the pin came without its release-signed pin bundle/u,
  )
})

void test('AC-23: a pin whose bundle names another image is refused', async () => {
  await assert.rejects(
    pinned(
      stepsSaying({ pin, pin_bundle: { ...bundle, image: `registry.example/other@${runtime}` } }),
      '',
      'BAORI_AWS_BASE_IMAGE',
    ),
    /the pin came without its release-signed pin bundle/u,
  )
})

void test('AC-23: a base image variable naming another digest is refused with the variable name', async () => {
  await assert.rejects(
    pinned(
      stepsSaying({ pin, pin_bundle: bundle }),
      `123456789012.dkr.ecr.eu-west-3.amazonaws.com/agent@${other}`,
      'BAORI_AWS_BASE_IMAGE',
    ),
    /BAORI_AWS_BASE_IMAGE names a digest that is not the pinned runtime/u,
  )
})

void test('AC-23: a base image variable naming the pinned digest, or none, gives the pin, its runtime, bundle and migration', async () => {
  const schema = { level: 3, breaking: false }
  const said = stepsSaying({ pin, pin_bundle: bundle, schema })
  for (const named of [`repo.example/agent@${runtime}`, 'repo.example/agent', '']) {
    const got = await pinned(said, named, 'BAORI_AWS_BASE_IMAGE')
    assert.equal(got.pin, pin)
    assert.equal(got.runtime, runtime)
    assert.deepEqual(got.bundle, bundle)
    assert.deepEqual(got.migration, schema)
  }
})

const pair = generateKeyPairSync('ec', {
  namedCurve: 'prime256v1',
  publicKeyEncoding: { type: 'spki', format: 'pem' },
})
const lockKey = generateKeyPairSync('ml-dsa-65').privateKey
const lockDates = { generation: 'release-1', validFrom: '2026-01-01T00:00:00Z' }
const records = [
  keyRecordOf('ecdsa-p256-sha256', pair.privateKey, lockDates),
  keyRecordOf('ml-dsa-65', lockKey, lockDates),
]
/** release-key.pub as pin.go reads it: the key records of one release key generation. */
const keyText = JSON.stringify(records)

/** Baori's two release locks over the payload, as the release pipeline writes them into the pin. */
const locksOf = (payload: Buffer): { keyid: string; sig: string }[] => {
  const signed = pae('application/vnd.baori.release.v1+json', payload)
  return [
    {
      keyid: records[0]?.kid ?? '',
      sig: sign('sha256', signed, pair.privateKey).toString('base64'),
    },
    { keyid: records[1]?.kid ?? '', sig: sign(null, signed, lockKey).toString('base64') },
  ]
}
const imageDigest = `sha256:${'9'.repeat(64)}`
const shippedImage = `registry.example:5000/baori/runtime@${imageDigest}`

const payloadOf = (change: Record<string, unknown> = {}): Buffer =>
  Buffer.from(
    JSON.stringify({
      critical: {
        type: 'cosign container image signature',
        image: { 'docker-manifest-digest': imageDigest },
        identity: { 'docker-reference': 'registry.example:5000/baori/runtime' },
      },
      ...change,
    }),
  )

const derOf = (payload: Buffer): Buffer =>
  sign('sha256', payload, { key: pair.privateKey, dsaEncoding: 'der' })

function shippedWith(
  runtime: Record<string, unknown>,
  key = keyText,
): { pin: string; key: string } {
  return { pin: JSON.stringify({ runtime }), key }
}

function signedRuntime(payload: Buffer, signature: string): Record<string, unknown> {
  return {
    image: shippedImage,
    payload: payload.toString('base64'),
    signature,
    locks: locksOf(payload),
  }
}

void test('AC-23: an unfilled shipped pin gives no runtime and a half filled or unreadable one is refused', () => {
  assert.equal(checkedRuntime({ pin: '{}', key: '' }), undefined)
  assert.equal(checkedRuntime({ pin: 'null', key: ' \n' }), undefined)
  assert.throws(
    () => checkedRuntime({ pin: 'not json', key: '' }),
    /runtime-pin\.json is not readable/u,
  )
  assert.throws(() => checkedRuntime({ pin: '{}', key: keyText }), /pins no runtime image/u)
  assert.throws(
    () => checkedRuntime({ pin: JSON.stringify({ runtime: { image: shippedImage } }), key: '' }),
    /carries no release key/u,
  )
  assert.throws(
    () => checkedRuntime({ pin: JSON.stringify({ runtime: { image: 7 } }), key: keyText }),
    /pins no runtime image/u,
  )
})

void test('AC-23: a release key that is not a list of key records is refused', () => {
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 }).publicKey.export({
    type: 'spki',
    format: 'pem',
  })
  for (const key of ['not a key', rsa, pair.publicKey])
    assert.throws(
      () => checkedRuntime(shippedWith(signedRuntime(payloadOf(), 'x'), key)),
      /not a list of key records/u,
    )
})

void test('AC-23: an image not named by digest and an image that is not signed are refused', () => {
  assert.throws(
    () => checkedRuntime(shippedWith({ image: 'registry.example/runtime:latest' })),
    /not named by digest/u,
  )
  assert.throws(() => checkedRuntime(shippedWith({ image: shippedImage })), /is not signed/u)
  assert.throws(
    () => checkedRuntime(shippedWith({ image: shippedImage, payload: 'eA==' })),
    /is not signed/u,
  )
})

void test('AC-23: a payload that is not a signed image document, names another digest or another repository is refused', () => {
  const bad: readonly [Buffer, RegExp][] = [
    [Buffer.from('not json'), /not a signed image document/u],
    [Buffer.from('{}'), /not a signed image document/u],
    [payloadOf({ critical: { type: 'other' } }), /not a signed image document/u],
    [
      payloadOf({ critical: { type: 'cosign container image signature', image: {} } }),
      /digest differs from the pin/u,
    ],
    [
      payloadOf({
        critical: {
          type: 'cosign container image signature',
          image: { 'docker-manifest-digest': imageDigest },
          identity: { 'docker-reference': 'other.example/runtime' },
        },
      }),
      /repository differs from the pin/u,
    ],
  ]
  for (const [payload, said] of bad)
    assert.throws(() => checkedRuntime(shippedWith(signedRuntime(payload, 'eA=='))), said)
})

void test('AC-23: a payload with no identity or an empty one is accepted when the signature verifies', () => {
  for (const identity of [undefined, { 'docker-reference': '' }]) {
    const payload = payloadOf({
      critical: {
        type: 'cosign container image signature',
        image: { 'docker-manifest-digest': imageDigest },
        identity,
      },
    })
    const signature = derOf(payload).toString('base64')
    assert.equal(checkedRuntime(shippedWith(signedRuntime(payload, signature))), shippedImage)
  }
})

void test('AC-23: a signature as raw DER, as base64 text, or in either cosign bundle form verifies', () => {
  const payload = payloadOf()
  const der = derOf(payload)
  const forms = [
    der.toString('base64'),
    Buffer.from(der.toString('base64')).toString('base64'),
    Buffer.from(JSON.stringify({ base64Signature: der.toString('base64') })).toString('base64'),
    Buffer.from(
      JSON.stringify({ messageSignature: { signature: der.toString('base64') } }),
    ).toString('base64'),
  ]
  for (const signature of forms)
    assert.equal(checkedRuntime(shippedWith(signedRuntime(payload, signature))), shippedImage)
})

void test('AC-23: a bundle with no signature, a broken bundle and a signature another key made are refused', () => {
  const payload = payloadOf()
  const wrapped = (text: string): string => Buffer.from(text).toString('base64')
  for (const signature of [
    wrapped('{"base64Signature":""}'),
    wrapped('{"x":1}'),
    wrapped('{broken'),
  ])
    assert.throws(
      () => checkedRuntime(shippedWith(signedRuntime(payload, signature))),
      /holds no signature/u,
    )
  const other = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
  const forged = sign('sha256', payload, { key: other.privateKey, dsaEncoding: 'der' })
  assert.throws(
    () => checkedRuntime(shippedWith(signedRuntime(payload, forged.toString('base64')))),
    /does not verify with Baori's release key/u,
  )
  assert.throws(
    () => checkedRuntime(shippedWith(signedRuntime(payload, wrapped('AAAA')))),
    /does not verify/u,
  )
})
