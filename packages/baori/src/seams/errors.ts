/**
 * The refusals of the Egret chain on the laptop: case and scrub, the frozen case test, the attack library, release,
 * the signers and policy:send. One constructor per code; each sentence says the fix and never holds case contents,
 * key material or a key path.
 */
import type { GateResult } from './release.js'
import type { ScanCount } from './scrub.js'
import { BuildError } from '../errors/BuildError.js'

/** The catalog entries of the Egret chain commands. */
export const egretChainCodes = [
  'case-scan-failed',
  'case-yaml-unsafe',
  'case-frozen',
  'case-not-found',
  'freeze-other-fingerprint',
  'attacks-expired',
  'attacks-serial-older',
  'release-gate-failed',
  'release-c8-previous',
  'release-c8-platform-twice',
  'release-c8-target-choice',
  'release-c8-personal-data',
  'release-author-unmatched',
  'signer-key-in-project',
  'signer-key-permissions',
  'signer-key-symlink',
  'signer-strict-test-key',
  'signer-helper-missing',
  'signer-helper-unsafe',
  'signer-helper-variable',
  'signer-helper-no-key',
  'signer-helper-device-failed',
  'signer-helper-test-build',
  'signer-helper-exit',
  'signer-helper-timeout',
  'signer-helper-reply',
  'signer-helper-key-mismatch',
  'signer-cancelled',
  'policy-send-ci',
  'policy-send-insecure',
  'policy-send-refused',
] as const

/** One code of the Egret chain commands. */
export type EgretChainCode = (typeof egretChainCodes)[number]

/** Makes the BuildError of one Egret chain code. */
function refusal(code: EgretChainCode): (sentence: string) => BuildError {
  return (sentence) => new BuildError(code, sentence)
}

function counted(found: readonly ScanCount[]): string {
  return found.map((one) => `${String(one.count)} ${one.kind}`).join(', ')
}

export function caseScanFailed(found: readonly ScanCount[]): BuildError {
  return refusal('case-scan-failed')(
    `The case still holds personal data (${counted(found)}). Rewrite each with a made-up value, then save it again.`,
  )
}

export function caseYamlUnsafe(reason: string): BuildError {
  return refusal('case-yaml-unsafe')(
    `The case file ${reason}. Save it as one plain YAML document with LF line endings, no byte-order mark and no anchors, aliases or tags.`,
  )
}

export function caseFrozen(id: string): BuildError {
  return refusal('case-frozen')(
    `Case ${id} and its case test are frozen by baori test --freeze, so neither can change. Leave both as they are, or add the new example as a new case with baori case:add.`,
  )
}

/** The freeze record cannot be read, so every case counts as frozen until it is fixed. */
export function frozenRecordBroken(reason: string): BuildError {
  return refusal('case-frozen')(
    `.baori/frozen.json cannot be read: ${reason}. Restore it from your last good copy, or run baori test --freeze <case-id> again for each frozen case.`,
  )
}

export function caseNotFound(id: string): BuildError {
  return refusal('case-not-found')(
    `There is no case ${id}. Check the id (C- and an uppercase ULID), or save the case first with baori case:add.`,
  )
}

export function freezeOtherFingerprint(id: string): BuildError {
  return refusal('freeze-other-fingerprint')(
    `Case ${id} is already frozen on another fingerprint. Restore the case file it was frozen on, or add the new example as a new case with baori case:add.`,
  )
}

export function attacksExpired(version: string, expiredAt: string): BuildError {
  return refusal('attacks-expired')(
    `The attack library baori-attacks ${version} expired at ${expiredAt}. Update baori to get the current library, then run baori test again.`,
  )
}

export function attacksSerialOlder(serial: number, seen: number): BuildError {
  return refusal('attacks-serial-older')(
    `The attack library has serial ${String(serial)}, older than serial ${String(seen)} this project already ran. Install the newer library, then run baori test again.`,
  )
}

export function releaseGateFailed(result: GateResult): BuildError {
  return refusal('release-gate-failed')(
    `The local gate failed: ${String(result.checks.failed)} checks, ${String(result.case_tests.failed)} case tests and ${String(result.attack_fixtures.failed)} attack fixtures. Run baori test, fix what it reports, then run baori release again.`,
  )
}

export function releaseC8Previous(sequence: number): BuildError {
  return refusal('release-c8-previous')(
    `Release ${String(sequence)} does not name the release before it. Keep .baori/ship/ of the last release in this folder, then run baori release again.`,
  )
}

export function releaseC8PlatformTwice(platform: string): BuildError {
  return refusal('release-c8-platform-twice')(
    `The release names platform ${platform} twice. Build one image per platform, then run baori release again.`,
  )
}

export function releaseC8TargetChoice(): BuildError {
  return refusal('release-c8-target-choice')(
    'A release carries either the source or images, never both or neither. Run baori release for the source, or baori release --image for images.',
  )
}

export function releaseC8PersonalData(where: string, found: readonly ScanCount[]): BuildError {
  return refusal('release-c8-personal-data')(
    `The release would hold personal data in ${where} (${counted(found)}). Rewrite it there with made-up values, then run baori release again.`,
  )
}

/** A warning for a test environment; production refuses the release on the server. */
export function releaseAuthorUnmatched(unmatched: number): BuildError {
  return refusal('release-author-unmatched')(
    `Authors of this source with no person in .baori/people.json: ${String(unmatched)}, so production will refuse it. Link each author in .baori/people.json, then run baori release again.`,
  )
}

export * from './server-refusals.js'
export * from './signer-errors.js'
