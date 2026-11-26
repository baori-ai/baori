import assert from 'node:assert/strict'
import { existsSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { runRelease, type ReleaseRun } from '../src/release/run-release.js'
import { signerCancelled } from '../src/seams/errors.js'
import { kitCases, passing } from './release/release-support.js'
import { runIn, scratchProject } from './release/release-projects.js'

const shipOf = (root: string): string[] => {
  const dir = join(root, '.baori/ship')
  return existsSync(dir) ? readdirSync(dir) : []
}

const withEmail = (): Plan => {
  const plan = structuredClone(kitCases()[0]?.plans[0]) as Plan & { manifest: { job: string } }
  plan.manifest.job = 'Answer made.up@example.test.'
  return plan
}

const failing = (scratch: ReturnType<typeof scratchProject>): [string, Partial<ReleaseRun>][] => [
  [
    'release-gate-failed',
    { gate: () => Promise.resolve({ ...passing, case_tests: { passed: 1, failed: 1 } }) },
  ],
  [
    'release-c8-personal-data',
    { build: () => Promise.resolve({ plans: [withEmail()], maxImageMb: undefined }) },
  ],
  [
    'release-sign-failed',
    {
      signer: () =>
        Promise.resolve({
          ...scratch.key.signer,
          sign: () => Promise.reject(new Error('no key.')),
        }),
    },
  ],
  [
    'signer-cancelled',
    {
      signer: () =>
        Promise.resolve({ ...scratch.key.signer, sign: () => Promise.reject(signerCancelled()) }),
    },
  ],
  ['release-sign-failed', { signer: () => Promise.reject(new Error('the helper vanished')) }],
]

// @obligation AC-43
void test('AC-43: a stopped release leaves no folder, says the fix, and the next release takes the same number', async () => {
  const scratch = scratchProject()
  try {
    for (const [code, more] of failing(scratch)) {
      await assert.rejects(runRelease(runIn(scratch, more)), (error: Error & { code?: string }) => {
        assert.equal(error.code, code)
        assert.match(error.message, /\. [A-Z][^.]*(run|sign|Run)[^.]*\./u)
        return true
      })
      assert.deepEqual(shipOf(scratch.root), [])
    }
    const released = await runRelease(runIn(scratch))
    assert.equal(released.sequence, 1)
    assert.deepEqual(shipOf(scratch.root), ['1'])
  } finally {
    scratch.drop()
  }
})

// @obligation AC-43
void test('AC-43: a release whose written files fail the check is removed and its number reused', async () => {
  const scratch = scratchProject()
  try {
    const stranger = { ...scratch.key.signer, keyid: `sha256:${'e'.repeat(64)}` }
    const run = runIn(scratch, { signer: () => Promise.resolve(stranger) })
    await assert.rejects(runRelease(run), (error: Error & { code?: string }) => {
      assert.equal(error.code, 'release-check-failed')
      assert.match(error.message, /not in \.baori\/trust\/trust-policy\.json/u)
      return true
    })
    assert.deepEqual(shipOf(scratch.root), [])
    assert.equal((await runRelease(runIn(scratch))).sequence, 1)
  } finally {
    scratch.drop()
  }
})
