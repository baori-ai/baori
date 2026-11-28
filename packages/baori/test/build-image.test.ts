import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildAgentImage } from '../src/cli/build/image/build-image.js'
import type { VerifyImage } from '../src/cli/build/image/cosign.js'
import type { BuildImage, ImageBuilt } from '../src/cli/build/image/docker.js'
import { payloadOf } from '../src/cli/build/image/simple-signing.js'

const bundleOf = (signature: string): string => JSON.stringify({ base64Signature: signature })

const scratch = (): string => mkdtempSync(join(tmpdir(), 'baori-image-'))

const builtOf = (bytes: number): ImageBuilt => ({
  tag: 'agent:latest',
  digest: 'sha256:abc',
  bytes,
})

interface FakeBuild {
  readonly build: BuildImage
  readonly state: { calls: number; dockerfile: string }
}

const fakeBuild = (bytes: number): FakeBuild => {
  const state = { calls: 0, dockerfile: '' }
  const build: BuildImage = (request) => {
    state.calls += 1
    state.dockerfile = request.dockerfileText
    return Promise.resolve({ ...builtOf(bytes), tag: request.tag })
  }
  return { build, state }
}

const base = (root: string, build: BuildImage) => ({
  root,
  tag: 'agent:latest',
  runtimeImage: 'baori-runtime:latest',
  port: 4317,
  maxMb: 500,
  build,
})

void test('a bundled model is refused before any docker build', async () => {
  const root = scratch()
  writeFileSync(join(root, 'model.gguf'), 'x')
  const seam = fakeBuild(1024)
  await assert.rejects(() => buildAgentImage(base(root, seam.build)), /bundles a model/)
  assert.equal(seam.state.calls, 0)
})

void test('a clean project builds with no warning under the ceiling', async () => {
  const root = scratch()
  const seam = fakeBuild(200 * 1024 * 1024)
  const result = await buildAgentImage(base(root, seam.build))
  assert.equal(seam.state.calls, 1)
  assert.equal(result.built.tag, 'agent:latest')
  assert.deepEqual(result.warnings, [])
  assert.equal(result.signed, undefined)
})

void test('an oversize image warns but does not fail', async () => {
  const root = scratch()
  const seam = fakeBuild(700 * 1024 * 1024)
  const result = await buildAgentImage(base(root, seam.build))
  const [warning] = result.warnings
  assert.ok(warning !== undefined)
  assert.match(warning, /over the 500 MB limit/)
})

void test('a sign key signs the simple-signing payload of the built digest through the seam', async () => {
  const root = scratch()
  const seam = fakeBuild(100 * 1024 * 1024)
  const result = await buildAgentImage({
    ...base(root, seam.build),
    signKey: '/keys/cosign.key',
    sign: ({ digest, keyPath }) => Promise.resolve(bundleOf(`sig(${digest},${keyPath})`)),
  })
  const { signed } = result
  assert.ok(signed)
  const payload = payloadOf('agent', 'sha256:abc')
  assert.equal(signed.digest, 'sha256:abc')
  assert.equal(signed.payload, payload)
  assert.equal(signed.signature, `sig(${payload},/keys/cosign.key)`)
})

void test('after signing it self-checks the signature with the public key when present', async () => {
  const root = scratch()
  const keyDir = scratch()
  const signKey = join(keyDir, 'cosign.key')
  writeFileSync(signKey, 'private')
  writeFileSync(join(keyDir, 'cosign.pub'), 'public')
  let verifiedWith = ''
  const verify: VerifyImage = ({ keyPath }) => {
    verifiedWith = keyPath
    return Promise.resolve(true)
  }
  await buildAgentImage({
    ...base(root, fakeBuild(1024).build),
    signKey,
    sign: ({ digest }) => Promise.resolve(bundleOf(`sig:${digest}`)),
    verify,
  })
  assert.equal(verifiedWith, join(keyDir, 'cosign.pub'))
})

// @obligation AC-7
void test('AC-7: the image carries the store choice only when baori build wrote .baori/store.json', async () => {
  const bare = scratch()
  const plain = fakeBuild(1024)
  await buildAgentImage(base(bare, plain.build))
  assert.doesNotMatch(plain.state.dockerfile, /store\.json/)
  const stored = scratch()
  mkdirSync(join(stored, '.baori'))
  writeFileSync(join(stored, '.baori', 'store.json'), '{"store":1,"connection":"main"}')
  const seam = fakeBuild(1024)
  await buildAgentImage(base(stored, seam.build))
  assert.match(seam.state.dockerfile, /^COPY \.baori\/store\.json \/var\/task\/store\.json$/m)
  assert.match(
    seam.state.dockerfile,
    /^COPY \.baori\/connections\.json \/var\/task\/connections\.json$/m,
  )
})
