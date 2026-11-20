import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { SignImage, VerifyImage } from '../src/cli/build/image/cosign.js'
import type { ImageBuilt } from '../src/cli/build/image/docker.js'
import { publicKeyOf, signBuilt, verifyBuilt } from '../src/cli/build/image/sign.js'

const built: ImageBuilt = { tag: 'agent:latest', digest: 'sha256:abc', bytes: 1024 }

const signWith =
  (key: string): SignImage =>
  ({ digest }) =>
    Promise.resolve(`sig:${key}:${digest}`)

const verifyAgainst =
  (key: string): VerifyImage =>
  ({ digest, keyPath, signature }) =>
    Promise.resolve(signature === `sig:${key}:${digest}` && keyPath === key)

void test('the public key is the .key swapped for .pub, or .pub appended', () => {
  assert.equal(publicKeyOf('/keys/cosign.key'), '/keys/cosign.pub')
  assert.equal(publicKeyOf('/keys/customer'), '/keys/customer.pub')
})

void test('signing returns the digest and the signature over it', async () => {
  const signed = await signBuilt(built, 'customer.key', signWith('customer.key'))
  assert.equal(signed.digest, 'sha256:abc')
  assert.equal(signed.signature, 'sig:customer.key:sha256:abc')
})

// Proves AC-7.
void test('AC-7: verification passes for the right key over the right digest', async () => {
  const signed = await signBuilt(built, 'customer.key', signWith('customer.key'))
  await verifyBuilt({
    built,
    keyPath: 'customer.key',
    signature: signed.signature,
    verify: verifyAgainst('customer.key'),
  })
})

// Proves AC-8.
void test('AC-8: a wrong key is refused', async () => {
  const signed = await signBuilt(built, 'customer.key', signWith('customer.key'))
  await assert.rejects(
    () =>
      verifyBuilt({
        built,
        keyPath: 'attacker.key',
        signature: signed.signature,
        verify: verifyAgainst('attacker.key'),
      }),
    /not signed with that key/,
  )
})

void test('a tampered image is refused', async () => {
  const signed = await signBuilt(built, 'customer.key', signWith('customer.key'))
  const tampered: ImageBuilt = { ...built, digest: 'sha256:def' }
  await assert.rejects(
    () =>
      verifyBuilt({
        built: tampered,
        keyPath: 'customer.key',
        signature: signed.signature,
        verify: verifyAgainst('customer.key'),
      }),
    /not signed with that key/,
  )
})
