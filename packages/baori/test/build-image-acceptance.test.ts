import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildCommand, type BuildCommandSeams } from '../src/cli/build-command.js'
import type { BuildImage } from '../src/cli/build/image/docker.js'
import { buildFlagsOf } from '../src/cli/parse-flags.js'
import { copyOf, keep } from './cli-support.js'

const noGuard: BuildCommandSeams['buildGuard'] = () =>
  Promise.reject(new Error('the guard build was not expected'))

const okBuild =
  (bytes: number): BuildImage =>
  (request) =>
    Promise.resolve({ tag: request.tag, digest: 'sha256:x', bytes })

async function inShop(body: (root: string) => Promise<void>): Promise<void> {
  const copy = copyOf('cli-shop')
  try {
    await body(copy.root)
  } finally {
    copy.drop()
  }
}

// Proves AC-4. (section 11.4 acceptance test 12)
void test('AC-4: baori build --image refuses an image that bundles model weights', () =>
  inShop(async (root) => {
    writeFileSync(join(root, 'model.safetensors'), 'weights')
    let built = false
    const seams: BuildCommandSeams = {
      buildGuard: noGuard,
      buildImage: (request) => {
        built = true
        return okBuild(1024)(request)
      },
    }
    const io = keep(root)
    await assert.rejects(
      () => buildCommand(buildFlagsOf(['--image']), io, seams),
      /bundles a model/,
    )
    assert.equal(built, false)
  }))

// Proves AC-5. (section 11.4 acceptance test 12)
void test('AC-5: baori build --image warns when the image is over the ceiling', () =>
  inShop(async (root) => {
    const seams: BuildCommandSeams = { buildGuard: noGuard, buildImage: okBuild(40 * 1024 * 1024) }
    const io = keep(root)
    const code = await buildCommand(buildFlagsOf(['--image', '--max-image-mb', '10']), io, seams)
    assert.equal(code, 0)
    assert.ok(
      io.lines.some((line) => line.includes('over the 10 MB limit')),
      io.lines.join('\n'),
    )
  }))

// Proves AC-10.
void test('AC-10: baori build without --image builds no image and calls no image seam', () =>
  inShop(async (root) => {
    let built = false
    const seams: BuildCommandSeams = {
      buildGuard: noGuard,
      buildImage: (request) => {
        built = true
        return okBuild(1024)(request)
      },
    }
    const code = await buildCommand(buildFlagsOf([]), keep(root), seams)
    assert.equal(code, 0)
    assert.equal(built, false)
  }))
