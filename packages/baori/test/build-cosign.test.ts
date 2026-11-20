import assert from 'node:assert/strict'
import { writeFileSync } from 'node:fs'
import { test } from 'node:test'

import { signWith, verifyWith } from '../src/cli/build/image/cosign.js'
import type { RunTool, ToolResult } from '../src/cli/build/image/run-tool.js'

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
    () => signWith(run)({ digest: 'd', keyPath: 'k' }),
    /cosign sign-blob failed: bad key/,
  )
})

void test('verification is true on a zero code and false otherwise', async () => {
  const pass: RunTool = () => Promise.resolve(ok)
  const fail: RunTool = () => Promise.resolve({ stdout: '', stderr: 'no', code: 1 })
  const request = { digest: 'd', keyPath: 'k.pub', signature: 'BUNDLE' }
  assert.equal(await verifyWith(pass)(request), true)
  assert.equal(await verifyWith(fail)(request), false)
})
