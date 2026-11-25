import assert from 'node:assert/strict'
import { verify } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { signWith, verifyWith } from '../src/cli/build/image/cosign.js'
import type { RunTool, ToolResult } from '../src/cli/build/image/run-tool.js'
import { payloadOf, signatureOf } from '../src/cli/ship/simple-signing.js'
import {
  digest,
  fresh,
  inShop,
  mine,
  printed,
  runIn,
  seamsOf,
  shipIn,
} from './ship/ship-deploy-support.js'

const ok: ToolResult = { stdout: '', stderr: '', code: 0 }

const bundleArg = (args: readonly string[]): string => {
  const at = args.indexOf('--bundle')
  return args[at + 1] ?? ''
}

void test('signing writes the digest, runs cosign, and returns the bundle', async () => {
  let signedDigest = ''
  const run: RunTool = (name, run2) => {
    signedDigest = name
    writeFileSync(bundleArg(run2.args), 'BUNDLE')
    return Promise.resolve(ok)
  }
  const bundle = await signWith(run)({ digest: 'sha256:abc', keyPath: '/k/cosign.key' })
  assert.equal(signedDigest, 'cosign')
  assert.equal(bundle, 'BUNDLE')
})

void test('a failed sign throws with what cosign said', async () => {
  const run: RunTool = () => Promise.resolve({ stdout: '', stderr: 'bad key', code: 1 })
  await assert.rejects(
    () => signWith(run)({ digest: 'd', keyPath: '/keys/customer.key' }),
    /cosign sign-blob failed: bad key/,
  )
})

void test('verification is true on a zero code, false when cosign says the signature does not verify, and an error when cosign fails otherwise', async () => {
  const pass: RunTool = () => Promise.resolve(ok)
  const refused: RunTool = () =>
    Promise.resolve({
      stdout: '',
      stderr: 'Error: invalid signature when validating ASN.1 encoded signature',
      code: 1,
    })
  const broken: RunTool = () => Promise.resolve({ stdout: '', stderr: 'no', code: 1 })
  const request = { digest: 'd', keyPath: 'k.pub', signature: 'BUNDLE' }
  assert.equal(await verifyWith(pass)(request), true)
  assert.equal(await verifyWith(refused)(request), false)
  await assert.rejects(verifyWith(broken)(request), /cosign verify-blob failed: no/u)
})

const imagesigFixture = join(import.meta.dirname, '../../../runtime/internal/imagesig/testdata')

/** What one signing path left: the simple-signing payload and the base64 signature over it. */
interface Made {
  readonly payload: string
  readonly signature: string
}

const checks = (made: Made): boolean =>
  verify('sha256', Buffer.from(made.payload), mine.publicKey, Buffer.from(made.signature, 'base64'))

// @obligation AC-18
void test('AC: build and ship sign one simple-signing format', () =>
  inShop(async (shop) => {
    const seams = seamsOf(fresh())
    const tag = 'registry.test/shop:1'
    const built = await runIn(
      shop,
      ['build', '--image', '--image-tag', tag, '--sign-key', shop.signing, '--json'],
      seams,
    )
    assert.equal(built.code, 0, printed(built.io))
    const summary = JSON.parse(built.io.lines.at(-1) ?? '{}') as { image: { signed: Made } }
    const fromBuild = summary.image.signed
    await shipIn(shop, ['--dry-run', '--image-tag', tag], seams)
    const fromShip: Made = {
      payload: readFileSync(join(shop.root, '.baori/ship/payload.json'), 'utf8'),
      signature: signatureOf(readFileSync(join(shop.root, '.baori/ship/signature.bundle'), 'utf8')),
    }
    assert.equal(fromBuild.payload, fromShip.payload)
    assert.equal(fromBuild.payload, payloadOf('registry.test/shop', digest))
    assert.ok(checks(fromBuild), 'the build signature does not verify over the payload')
    assert.ok(checks(fromShip), 'the ship signature does not verify over the payload')
    const fixtureDigest = readFileSync(join(imagesigFixture, 'digest'), 'utf8').trim()
    assert.equal(
      payloadOf('registry.example.test/acme/agent', fixtureDigest),
      readFileSync(join(imagesigFixture, 'payload.json'), 'utf8').trim(),
      'the payload is not the document imagesig.CheckImage accepts in TestVerifyCosignFixtures',
    )
  }))
