import assert from 'node:assert/strict'
import { test } from 'node:test'

import { BuildError } from '../src/errors/BuildError.js'
import * as chain from '../src/seams/errors.js'
import type { EgretChainCode } from '../src/seams/errors.js'

const found = [
  { kind: 'email', count: 2 },
  { kind: 'phone', count: 1 },
] as const
const gate = {
  checks: { passed: 4, failed: 1 },
  case_tests: { passed: 1, failed: 0 },
  attack_fixtures: { passed: 3, failed: 2 },
}
const id = 'C-01M89HTRXP29V1Q0SWGP814FR5'

const made: readonly (readonly [EgretChainCode, BuildError])[] = [
  ['case-scan-failed', chain.caseScanFailed(found)],
  ['case-yaml-unsafe', chain.caseYamlUnsafe('has a CR line ending')],
  ['case-frozen', chain.caseFrozen(id)],
  ['case-frozen', chain.frozenRecordBroken('it is not JSON')],
  ['case-not-found', chain.caseNotFound(id)],
  ['freeze-other-fingerprint', chain.freezeOtherFingerprint(id)],
  ['attacks-expired', chain.attacksExpired('1.0.0', '2026-12-01T00:00:00Z')],
  ['attacks-serial-older', chain.attacksSerialOlder(3, 4)],
  ['release-gate-failed', chain.releaseGateFailed(gate)],
  ['release-c8-previous', chain.releaseC8Previous(3)],
  ['release-c8-platform-twice', chain.releaseC8PlatformTwice('linux/arm64')],
  ['release-c8-target-choice', chain.releaseC8TargetChoice()],
  ['release-c8-personal-data', chain.releaseC8PersonalData('a never sentence', found)],
  ['release-author-unmatched', chain.releaseAuthorUnmatched(1)],
  ['signer-key-in-project', chain.signerKeyInProject()],
  ['signer-key-permissions', chain.signerKeyPermissions()],
  ['signer-key-symlink', chain.signerKeySymlink()],
  ['signer-strict-test-key', chain.signerStrictTestKey()],
  ['signer-helper-missing', chain.signerHelperMissing()],
  ['signer-helper-unsafe', chain.signerHelperUnsafe()],
  ['signer-helper-variable', chain.signerHelperVariable()],
  ['signer-helper-no-key', chain.signerHelperNoKey()],
  ['signer-helper-device-failed', chain.signerHelperDeviceFailed()],
  ['signer-helper-test-build', chain.signerHelperTestBuild()],
  ['signer-helper-exit', chain.signerHelperExit(2)],
  ['signer-helper-timeout', chain.signerHelperTimeout()],
  ['signer-helper-reply', chain.signerHelperReply()],
  ['signer-helper-key-mismatch', chain.signerHelperKeyMismatch()],
  ['signer-cancelled', chain.signerCancelled()],
  ['policy-send-ci', chain.policySendCi()],
  ['policy-send-insecure', chain.policySendInsecure('http://runtime.example.test')],
  ['policy-send-refused', chain.policySendRefused('policy-stale', 'The policy is older.')],
]

const fixVerbs =
  /\b(Rewrite|Save|Leave|Restore|Check|Update|Install|Keep|Build|Run|Link|Set|Make|Replace|Sign|Pass|Pick|Fix)\b/

const fixMore = /\b(Run|Pick|Send|Open|Read|Use|Pull|Release|Deploy|Sign|Update|Roll|Change)\b/u

const sentenceOf = (code: EgretChainCode): string => {
  const one = made.find(([named]) => named === code)
  assert.ok(one !== undefined, `no constructor makes ${code}`)
  return one[1].message
}

// @obligation AC-35
void test('each Egret chain CLI code has a constructor (AC-35)', () => {
  assert.deepEqual([...new Set(made.map(([code]) => code))], [...chain.egretChainCodes])
})

// @obligation AC-35
void test('each constructor raises a BuildError with its own code (AC-35)', () => {
  for (const [code, error] of made) {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, code)
  }
})

// @obligation AC-35
void test('each sentence is one line that says the fix (AC-35)', () => {
  for (const [code, error] of made) {
    assert.doesNotMatch(error.message, /\n|\u2014/, code)
    assert.match(error.message, /\.$/, code)
    assert.match(error.message, fixVerbs, code)
  }
})

// @obligation AC-35
void test('a scan refusal names kinds and counts only (AC-35)', () => {
  assert.match(sentenceOf('case-scan-failed'), /\(2 email, 1 phone\)/)
})

// @obligation AC-35
void test('a gate refusal counts what failed in each part (AC-35)', () => {
  assert.match(sentenceOf('release-gate-failed'), /1 checks, 0 case tests and 2 attack fixtures/)
})

// @obligation AC-35
void test('an unmatched author asks for a link in .baori/people.json (AC-35)', () => {
  assert.match(sentenceOf('release-author-unmatched'), /Link each author in \.baori\/people\.json/)
})

// @obligation AC-35
void test('a refused policy send carries the server code and sentence (AC-35)', () => {
  assert.match(sentenceOf('policy-send-refused'), /with policy-stale: The policy is older\. Fix/)
})

// @obligation EF-03
void test('EF-03: each of the 19 FR-5 codes and the 2 review added has one laptop sentence that says the fix and holds no key or person', async () => {
  const { deployPinMismatch } = await import('../src/errors/deploy/deploy-errors.js')
  const { releaseCiProduction, releaseCiPrompt } = await import('../src/release/release-errors.js')
  const { catalogCodes } = await import('../src/errors/codes.js')
  const all = [
    ...chain.serverRefusalCodes.map((code) => chain.serverRefusal(code)),
    deployPinMismatch(),
    releaseCiProduction(),
    releaseCiPrompt(),
  ]
  assert.equal(all.length, 21)
  assert.equal(new Set(all.map((one) => one.code)).size, 21)
  for (const error of all) {
    assert.ok(error instanceof BuildError)
    assert.ok((catalogCodes as readonly string[]).includes(error.code), error.code)
    assert.doesNotMatch(error.message, /\n|\u2014|sha256:|@/u, error.code)
    assert.match(error.message, /\.$/u, error.code)
    assert.match(error.message, fixMore, error.code)
  }
})
