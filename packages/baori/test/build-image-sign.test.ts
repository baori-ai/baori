import assert from 'node:assert/strict'
import { generateKeyPairSync, sign, verify, type KeyObject } from 'node:crypto'
import { test } from 'node:test'

import { signWith, type SignImage, type VerifyImage } from '../src/cli/build/image/cosign.js'
import type { ImageBuilt } from '../src/cli/build/image/docker.js'
import {
  publicKeyOf,
  repositoryOf,
  signBuilt,
  verifyBuilt,
  verifySigned,
} from '../src/cli/build/image/sign.js'
import type { RunTool } from '../src/cli/build/image/run-tool.js'
import { payloadOf } from '../src/cli/build/image/simple-signing.js'

const built: ImageBuilt = {
  tag: '127.0.0.1:5055/acme/agent:1',
  digest: `sha256:${'ab'.repeat(32)}`,
  bytes: 1024,
}

const customer = generateKeyPairSync('ec', { namedCurve: 'P-256' })
const attacker = generateKeyPairSync('ec', { namedCurve: 'P-256' })

/** Signs the blob as cosign does: ECDSA P-256 over its SHA-256, DER, base64, inside a bundle. */
const signWithKey =
  (key: KeyObject): SignImage =>
  ({ digest }) =>
    Promise.resolve(
      JSON.stringify({
        messageSignature: {
          signature: sign('sha256', Buffer.from(digest), key).toString('base64'),
        },
      }),
    )

/** Verifies a bundle over the blob with the public key, as cosign verify-blob does. */
const verifyWithKey =
  (key: KeyObject): VerifyImage =>
  ({ digest, signature }) => {
    const parsed = JSON.parse(signature) as { messageSignature: { signature: string } }
    const der = Buffer.from(parsed.messageSignature.signature, 'base64')
    return Promise.resolve(verify('sha256', Buffer.from(digest), key, der))
  }

void test('the public key is the .key swapped for .pub, or .pub appended', () => {
  assert.equal(publicKeyOf('/keys/cosign.key'), '/keys/cosign.pub')
  assert.equal(publicKeyOf('/keys/customer'), '/keys/customer.pub')
})

void test('the repository is the tag without its version, a registry port kept', () => {
  assert.equal(repositoryOf('127.0.0.1:5055/acme/agent:1'), '127.0.0.1:5055/acme/agent')
  assert.equal(repositoryOf('agent'), 'agent')
})

void test('signing returns the simple-signing payload of the digest and the signature over it', async () => {
  const signed = await signBuilt(built, 'customer.key', signWithKey(customer.privateKey))
  assert.equal(signed.digest, built.digest)
  assert.equal(signed.repository, '127.0.0.1:5055/acme/agent')
  assert.equal(signed.payload, payloadOf('127.0.0.1:5055/acme/agent', built.digest))
  assert.ok(
    verify(
      'sha256',
      Buffer.from(signed.payload),
      customer.publicKey,
      Buffer.from(signed.signature, 'base64'),
    ),
  )
})

// Proves AC-7.
void test('AC-7: verification passes for the right key over the right payload', async () => {
  const signed = await signBuilt(built, 'customer.key', signWithKey(customer.privateKey))
  await verifySigned({
    tag: built.tag,
    signed,
    keyPath: 'customer.pub',
    verify: verifyWithKey(customer.publicKey),
  })
})

// Proves AC-8.
void test('AC-8: a wrong key is refused', async () => {
  const signed = await signBuilt(built, 'customer.key', signWithKey(customer.privateKey))
  await assert.rejects(
    () =>
      verifySigned({
        tag: built.tag,
        signed,
        keyPath: 'attacker.pub',
        verify: verifyWithKey(attacker.publicKey),
      }),
    /not signed with that key/,
  )
})

void test('a tampered image is refused, whether its digest or its payload changed', async () => {
  const signed = await signBuilt(built, 'customer.key', signWithKey(customer.privateKey))
  const otherDigest = { ...signed, digest: `sha256:${'cd'.repeat(32)}` }
  const otherPayload = { ...signed, payload: payloadOf(signed.repository, otherDigest.digest) }
  for (const tampered of [otherDigest, otherPayload]) {
    await assert.rejects(
      () =>
        verifySigned({
          tag: built.tag,
          signed: tampered,
          keyPath: 'customer.pub',
          verify: verifyWithKey(customer.publicKey),
        }),
      /not signed with that key/,
    )
  }
})

void test('deploy keeps checking a payload file with its bundle through verifyBuilt', async () => {
  const signed = await signBuilt(built, 'customer.key', signWithKey(customer.privateKey))
  await verifyBuilt({
    built: { tag: built.tag, digest: signed.payload, bytes: 0 },
    keyPath: 'customer.pub',
    signature: signed.bundle,
    verify: verifyWithKey(customer.publicKey),
  })
  await assert.rejects(
    () =>
      verifyBuilt({
        built: { tag: built.tag, digest: signed.payload, bytes: 0 },
        keyPath: 'attacker.pub',
        signature: signed.bundle,
        verify: verifyWithKey(attacker.publicKey),
      }),
    /not signed with that key/,
  )
})

const keyBody = customer.privateKey.export({ type: 'pkcs8', format: 'pem' })

// @obligation AC-20
void test('AC: no key path or body is logged', async () => {
  const keyPath = '/secret/keys/customer.key'
  const said: string[] = []
  const run: RunTool = (name, how) => {
    said.push(`${name} ${how.args.join(' ')}`)
    return Promise.resolve({
      stdout: '',
      stderr: `error: could not read ${keyPath}:\n${keyBody}\nwrong password for ${keyPath}`,
      code: 1,
    })
  }
  const failed = await signBuilt(built, keyPath, signWith(run)).catch((error: unknown) => error)
  assert.ok(failed instanceof Error)
  assert.deepEqual(said.length, 1)
  assert.match(said[0] ?? '', /--tlog-upload=false/)
  assert.ok(!failed.message.includes(keyPath), failed.message)
  assert.ok(!failed.message.includes('PRIVATE KEY'), failed.message)
  assert.ok(!failed.message.includes(keyBody.split('\n')[1] ?? keyBody), failed.message)
  assert.match(failed.message, /cosign sign-blob failed: error: could not read \[key file\]/)
  const refused = await verifySigned({
    tag: built.tag,
    signed: await signBuilt(built, keyPath, signWithKey(customer.privateKey)),
    keyPath,
    verify: verifyWithKey(attacker.publicKey),
  }).catch((error: unknown) => error)
  assert.ok(refused instanceof Error)
  assert.ok(!refused.message.includes(keyPath) && !refused.message.includes('PRIVATE KEY'))
})
