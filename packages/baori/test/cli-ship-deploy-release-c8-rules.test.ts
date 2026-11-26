import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Plan, Release } from '@baori/contract'

import { releaseBytesOf } from '../src/release/body.js'
import { checkRules, scannedTexts } from '../src/release/rules.js'
import { runRelease } from '../src/release/run-release.js'
import { contractJson, emailScanner, kitCases } from './release/release-support.js'
import { runIn, scratchProject } from './release/release-projects.js'

const sample = (): Release => contractJson('conformance/release/pass/source-target.json') as Release

const refusedWith = (code: string) => (error: Error & { code?: string }) => {
  assert.equal(error.code, code, error.message)
  assert.match(error.message, /baori release/u)
  return true
}

const rules = (release: Release): void => {
  checkRules(release, releaseBytesOf(release), emailScanner)
}

// @obligation AC-21
void test('AC-21: a release at sequence 3 with no previous is refused with release-c8-previous', () => {
  assert.throws(() => {
    rules({ ...sample(), sequence: 3, previous: null })
  }, refusedWith('release-c8-previous'))
  assert.throws(() => {
    rules({ ...sample(), sequence: 1 })
  }, refusedWith('release-c8-previous'))
})

// @obligation AC-21
void test('AC-21: a release naming the same platform twice is refused with release-c8-platform-twice', () => {
  const image = { registry: 'localhost', repository: 'shop', digest: `sha256:${'c'.repeat(64)}` }
  const target = { platform: 'linux/amd64', image }
  const imageOnly: Release = { ...sample(), source_build: undefined } as unknown as Release
  assert.throws(() => {
    rules({ ...imageOnly, targets: [target, target] })
  }, refusedWith('release-c8-platform-twice'))
  assert.throws(() => {
    rules({ ...sample(), targets: [target] })
  }, refusedWith('release-c8-target-choice'))
  assert.throws(() => {
    rules(imageOnly)
  }, refusedWith('release-c8-target-choice'))
})

// @obligation AC-21
void test('AC-21: a never-line holding an email is refused before anything is written and .baori/ship stays empty', async () => {
  const scratch = scratchProject()
  try {
    const plan = structuredClone(kitCases()[0]?.plans[0]) as Plan & {
      manifest: { never: string[] }
    }
    plan.manifest.never = ['Never write to made.up@example.test.']
    const run = runIn(scratch, {
      build: () => Promise.resolve({ plans: [plan], maxImageMb: undefined }),
    })
    await assert.rejects(runRelease(run), (error: Error & { code?: string }) => {
      assert.equal(error.code, 'release-c8-personal-data')
      assert.match(error.message, /agent refund never line 1 \(1 email\)/u)
      assert.ok(!error.message.includes('made.up@'))
      return true
    })
    assert.equal(existsSync(join(scratch.root, '.baori/ship')), false)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-21
void test('AC-21: a missing previous release folder is refused before anything new is written', async () => {
  const scratch = scratchProject()
  try {
    mkdirSync(join(scratch.root, '.baori/ship/2'), { recursive: true })
    await assert.rejects(runRelease(runIn(scratch)), refusedWith('release-c8-previous'))
    assert.deepEqual(readdirSync(join(scratch.root, '.baori/ship')), ['2'])
  } finally {
    scratch.drop()
  }
})

// @obligation AC-21
void test('AC-21: the scanner reads every sentence, host, approval who, check name and the repository', () => {
  const release = {
    ...sample(),
    source: { ...sample().source, repository: 'https://git.example/shop' },
  }
  const projection = kitCases()[1]?.projection as Release['projection']
  const where = scannedTexts({ ...release, projection }).map((one) => one.where)
  for (const want of [
    'agent refund job',
    'agent refund success',
    'agent refund never line 2',
    'agent order-status host 1',
    'agent refund approval four-eyes',
    'gate check 1',
    'source.repository',
  ])
    assert.ok(where.includes(want), want)
})

// @obligation AC-21
void test('AC-21: a release that breaks the C8 schema or is over 1 MiB is refused', () => {
  const broken = { ...sample(), release_id: 'not-an-id' }
  assert.throws(() => {
    rules(broken)
  }, refusedWith('release-check-failed'))
  const big = sample()
  assert.throws(() => {
    checkRules(big, new Uint8Array(1024 * 1024 + 1), emailScanner)
  }, refusedWith('release-c8-too-large'))
})
