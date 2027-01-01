import type { CatalogCode } from '../../src/index.js'
import { casePathsOf, normalisedBytes } from '../../src/seams/case.js'
import * as chain from '../../src/seams/errors.js'

const raises = (build: () => Error) => async (): Promise<void> => {
  await Promise.resolve()
  throw build()
}

const none = {
  checks: { passed: 1, failed: 0 },
  case_tests: { passed: 1, failed: 0 },
  attack_fixtures: { passed: 1, failed: 0 },
}
const failing = { ...none, checks: { passed: 0, failed: 2 } }
const found = [{ kind: 'email' as const, count: 1 }]

const reaches = (body: () => unknown) => async (): Promise<void> => {
  await Promise.resolve()
  body()
}

/** The catalog cases of the Egret chain commands on the laptop. */
export const egretChainCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] =
  [
    ['case-scan-failed', 'a case that holds an email', raises(() => chain.caseScanFailed(found))],
    ['case-yaml-unsafe', 'a case file with a CR', reaches(() => normalisedBytes('a: 1\r\n'))],
    [
      'case-frozen',
      'a frozen case',
      raises(() => chain.caseFrozen('C-01J00000000000000000000000')),
    ],
    ['case-not-found', 'a case id outside its pattern', reaches(() => casePathsOf('../x'))],
    [
      'freeze-other-fingerprint',
      'a freeze on another fingerprint',
      raises(() => chain.freezeOtherFingerprint('C-01J00000000000000000000000')),
    ],
    [
      'attacks-expired',
      'an expired attack library',
      raises(() => chain.attacksExpired('1.0.0', '2026-01-01')),
    ],
    [
      'attacks-serial-older',
      'an older attack library',
      raises(() => chain.attacksSerialOlder(1, 2)),
    ],
    ['release-gate-failed', 'a failing local gate', raises(() => chain.releaseGateFailed(failing))],
    [
      'release-c8-previous',
      'a release that skips the one before',
      raises(() => chain.releaseC8Previous(2)),
    ],
    [
      'release-c8-platform-twice',
      'a platform named twice',
      raises(() => chain.releaseC8PlatformTwice('linux/amd64')),
    ],
    [
      'release-c8-target-choice',
      'a release of source and images',
      raises(() => chain.releaseC8TargetChoice()),
    ],
    [
      'release-c8-personal-data',
      'a release with personal data',
      raises(() => chain.releaseC8PersonalData('the source', found)),
    ],
    [
      'release-author-unmatched',
      'an author with no person',
      raises(() => chain.releaseAuthorUnmatched(1)),
    ],
    [
      'signer-key-in-project',
      'a test key inside the project',
      raises(() => chain.signerKeyInProject()),
    ],
    [
      'signer-key-permissions',
      'a test key others can read',
      raises(() => chain.signerKeyPermissions()),
    ],
    ['signer-key-symlink', 'a test key that is a link', raises(() => chain.signerKeySymlink())],
    [
      'signer-strict-test-key',
      'a strict release with the test key',
      raises(() => chain.signerStrictTestKey()),
    ],
    [
      'signer-helper-missing',
      'a missing presence helper',
      raises(() => chain.signerHelperMissing()),
    ],
    [
      'signer-helper-unsafe',
      'the presence helper: unsafe',
      raises(() => chain.signerHelperUnsafe()),
    ],
    [
      'signer-helper-variable',
      'the presence helper: variable',
      raises(() => chain.signerHelperVariable()),
    ],
    [
      'signer-helper-no-key',
      'the presence helper: no-key',
      raises(() => chain.signerHelperNoKey()),
    ],
    [
      'signer-helper-device-failed',
      'the presence helper: device-failed',
      raises(() => chain.signerHelperDeviceFailed()),
    ],
    [
      'signer-helper-test-build',
      'the presence helper: test-build',
      raises(() => chain.signerHelperTestBuild()),
    ],
    ['signer-helper-exit', 'a presence helper that exits', raises(() => chain.signerHelperExit(2))],
    [
      'signer-helper-timeout',
      'a presence helper that waits',
      raises(() => chain.signerHelperTimeout()),
    ],
    [
      'signer-helper-reply',
      'a presence helper reply that does not read',
      raises(() => chain.signerHelperReply()),
    ],
    [
      'signer-helper-key-mismatch',
      'a presence helper with another key',
      raises(() => chain.signerHelperKeyMismatch()),
    ],
    ['signer-cancelled', 'a cancelled signature', raises(() => chain.signerCancelled())],
    ['policy-send-ci', 'policy:send in CI', raises(() => chain.policySendCi())],
    [
      'policy-send-insecure',
      'a plain http runtime address',
      raises(() => chain.policySendInsecure('http://x.example')),
    ],
    [
      'policy-send-refused',
      'a refused trust policy',
      raises(() => chain.policySendRefused('policy-too-big', 'The body is too large.')),
    ],
  ]
