import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkRelease, type Release } from '@baori/contract'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { laptopPlatform } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { localPolicy } from '../src/release/identity.js'
import { runRelease } from '../src/release/run-release.js'
import { keep } from './cli-support.js'
import { contractJson } from './release/release-support.js'
import { commandSeams, runIn, scratchProject, shopProject } from './release/release-projects.js'

type Coded = Error & { code?: string }

const caseId = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const fingerprint = `sha256:${'9'.repeat(64)}`

const freeze = (root: string, caseTest: unknown): void => {
  const frozen = {
    cases: {
      [caseId]: { fingerprint, case_test: `sha256:${'8'.repeat(64)}`, made_up: fingerprint },
    },
  }
  writeFileSync(join(root, '.baori/frozen.json'), JSON.stringify(frozen))
  mkdirSync(join(root, 'tests/cases'), { recursive: true })
  const text = typeof caseTest === 'string' ? caseTest : JSON.stringify(caseTest)
  writeFileSync(join(root, `tests/cases/${caseId}.case-test.json`), text)
}

const releaseAt = (folder: string): Release => {
  const read = checkRelease(JSON.parse(readFileSync(join(folder, 'release.json'), 'utf8')))
  assert.ok(read.ok)
  return read.value
}

// @obligation AC-20
void test('AC-20: the gate receipt names every frozen case by fingerprint and the attack fixtures it ran', async () => {
  const scratch = scratchProject()
  try {
    freeze(scratch.root, contractJson('conformance/case-test/pass/frozen.json'))
    const { folder } = await runRelease(runIn(scratch))
    const { gate } = releaseAt(folder)
    assert.deepEqual(gate.case_tests, [{ case_id: caseId, digest: fingerprint }])
    assert.deepEqual(gate.attack_fixtures, [
      { library: 'baori-attacks', id: 'case-body-injection', version: '1.0.0' },
    ])
    assert.deepEqual(gate.checks, [{ name: 'checks', verdict: 'pass', strength: 'deterministic' }])
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: a frozen case with a missing or broken case test is refused', async () => {
  const scratch = scratchProject()
  try {
    for (const broken of ['{', { case_id: caseId }]) {
      freeze(scratch.root, broken)
      await assert.rejects(runRelease(runIn(scratch)), (error: Coded) => {
        assert.equal(error.code, 'release-input-broken')
        return true
      })
    }
    assert.equal(existsSync(join(scratch.root, '.baori/ship')), false)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: the image target names the laptop image by digest and writes no source archive', async () => {
  const scratch = scratchProject()
  try {
    const warned: string[] = []
    const digest = `sha256:${'d'.repeat(64)}`
    const image = {
      build: () => Promise.resolve({ tag: 'shop:latest', digest, bytes: 900 * 1024 * 1024 }),
      platform: 'linux/arm64',
      warn: (line: string) => warned.push(line),
    }
    const { folder } = await runRelease(runIn(scratch, { target: 'image', image }))
    const release = releaseAt(folder)
    assert.deepEqual(release.targets, [
      { platform: 'linux/arm64', image: { registry: 'localhost', repository: 'shop', digest } },
    ])
    assert.equal(release.source_build, undefined)
    assert.equal(existsSync(join(folder, 'source.tar.zst')), false)
    assert.equal(warned.filter((line) => !line.includes('people.json')).length, 1)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: baori release --image --sign strict builds the image and asks for the strict signer', async () => {
  const scratch = shopProject()
  try {
    const scopes: string[] = []
    const seams = commandSeams(scratch)
    const digest = `sha256:${'e'.repeat(64)}`
    const io = keep(scratch.root)
    const code = await releaseCommand(releaseFlagsOf(['--image', '--sign', 'strict']), io, {
      ...seams,
      buildImage: (request) => Promise.resolve({ tag: request.tag, digest, bytes: 1024 }),
      release: {
        ...seams.release,
        signer: (scope) => {
          scopes.push(scope)
          return Promise.resolve(scratch.key.signer)
        },
      },
    })
    assert.equal(code, 0, io.errors.join('\n'))
    assert.deepEqual(scopes, ['strict'])
    const release = releaseAt(join(scratch.root, '.baori/ship/1'))
    assert.equal(release.targets?.[0]?.platform, laptopPlatform(process.arch))
    assert.equal(laptopPlatform('arm64'), 'linux/arm64')
    assert.equal(laptopPlatform('x64'), 'linux/amd64')
  } finally {
    scratch.drop()
  }
})

// @obligation AC-20
void test('AC-20: release flags default to the source and the test signer, and refuse another scope', () => {
  assert.deepEqual(releaseFlagsOf([]), {
    target: 'source',
    sign: 'test',
    environment: 'staging',
    fromRef: true,
  })
  assert.throws(() => releaseFlagsOf(['--sign', 'loud']), /--sign takes test or strict/u)
})

// @obligation AC-20
void test('AC-20: a policy key of an algorithm this build does not know is left out of the trusted keys', () => {
  const scratch = scratchProject()
  try {
    const file = join(scratch.root, '.baori/trust/trust-policy.json')
    const policy = JSON.parse(readFileSync(file, 'utf8')) as { keys: Record<string, unknown>[] }
    const future = {
      ...policy.keys[0],
      key_id: `sha256:${'f'.repeat(64)}`,
      algorithm: 'future-sig',
    }
    writeFileSync(file, JSON.stringify({ ...policy, keys: [...policy.keys, future] }))
    assert.deepEqual(
      localPolicy(scratch.root).keys.map((key) => key.keyid),
      [scratch.key.signer.keyid],
    )
  } finally {
    scratch.drop()
  }
})
