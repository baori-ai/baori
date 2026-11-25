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
const refusal =
  (code: EgretChainCode) =>
  (sentence: string): BuildError =>
    new BuildError(code, sentence)

const counted = (found: readonly ScanCount[]): string =>
  found.map((one) => `${String(one.count)} ${one.kind}`).join(', ')

const helperFix =
  'Check that the Baori presence helper is installed and up to date, then sign again.'

export const caseScanFailed = (found: readonly ScanCount[]): BuildError =>
  refusal('case-scan-failed')(
    `The case still holds personal data (${counted(found)}). Rewrite each with a made-up value, then save it again.`,
  )

export const caseYamlUnsafe = (reason: string): BuildError =>
  refusal('case-yaml-unsafe')(
    `The case file ${reason}. Save it as one plain YAML document with LF line endings, no byte-order mark and no anchors, aliases or tags.`,
  )

export const caseFrozen = (id: string): BuildError =>
  refusal('case-frozen')(
    `Case ${id} and its case test are frozen by baori test --freeze, so neither can change. Leave both as they are, or add the new example as a new case with baori case:add.`,
  )

/** The freeze record cannot be read, so every case counts as frozen until it is fixed. */
export const frozenRecordBroken = (reason: string): BuildError =>
  refusal('case-frozen')(
    `.baori/frozen.json cannot be read: ${reason}. Restore it from your last good copy, or run baori test --freeze <case-id> again for each frozen case.`,
  )

export const caseNotFound = (id: string): BuildError =>
  refusal('case-not-found')(
    `There is no case ${id}. Check the id (C- and an uppercase ULID), or save the case first with baori case:add.`,
  )

export const freezeOtherFingerprint = (id: string): BuildError =>
  refusal('freeze-other-fingerprint')(
    `Case ${id} is already frozen on another fingerprint. Restore the case file it was frozen on, or add the new example as a new case with baori case:add.`,
  )

export const attacksExpired = (version: string, expiredAt: string): BuildError =>
  refusal('attacks-expired')(
    `The attack library baori-attacks ${version} expired at ${expiredAt}. Update baori to get the current library, then run baori test again.`,
  )

export const attacksSerialOlder = (serial: number, seen: number): BuildError =>
  refusal('attacks-serial-older')(
    `The attack library has serial ${String(serial)}, older than serial ${String(seen)} this project already ran. Install the newer library, then run baori test again.`,
  )

export const releaseGateFailed = (result: GateResult): BuildError =>
  refusal('release-gate-failed')(
    `The local gate failed: ${String(result.checks.failed)} checks, ${String(result.case_tests.failed)} case tests and ${String(result.attack_fixtures.failed)} attack fixtures. Run baori test, fix what it reports, then run baori release again.`,
  )

export const releaseC8Previous = (sequence: number): BuildError =>
  refusal('release-c8-previous')(
    `Release ${String(sequence)} does not name the release before it. Keep .baori/ship/ of the last release in this folder, then run baori release again.`,
  )

export const releaseC8PlatformTwice = (platform: string): BuildError =>
  refusal('release-c8-platform-twice')(
    `The release names platform ${platform} twice. Build one image per platform, then run baori release again.`,
  )

export const releaseC8TargetChoice = (): BuildError =>
  refusal('release-c8-target-choice')(
    'A release carries either the source or images, never both or neither. Run baori release for the source, or baori release --image for images.',
  )

export const releaseC8PersonalData = (where: string, found: readonly ScanCount[]): BuildError =>
  refusal('release-c8-personal-data')(
    `The release would hold personal data in ${where} (${counted(found)}). Rewrite it there with made-up values, then run baori release again.`,
  )

/** A warning for a test environment; production refuses the release on the server. */
export const releaseAuthorUnmatched = (unmatched: number): BuildError =>
  refusal('release-author-unmatched')(
    `Authors of this source with no person in .baori/people.json: ${String(unmatched)}, so production will refuse it. Link each author in .baori/people.json, then run baori release again.`,
  )

export const signerKeyInProject = (): BuildError =>
  refusal('signer-key-in-project')(
    'The test key would sit inside the project folder, where git could commit it. Set XDG_CONFIG_HOME to a folder outside the project, then sign again.',
  )

export const signerKeyPermissions = (): BuildError =>
  refusal('signer-key-permissions')(
    'The test key file can be read by others. Make it readable by you only (chmod 600, folder 700), then sign again.',
  )

export const signerKeySymlink = (): BuildError =>
  refusal('signer-key-symlink')(
    'The test key file is a symbolic link. Replace the link with the key file itself, or remove it to make a new test key, then sign again.',
  )

export const signerStrictTestKey = (): BuildError =>
  refusal('signer-strict-test-key')(
    'A strict release cannot be signed with the test key. Sign with --sign strict through the Baori presence helper, or release with --sign test for a test environment.',
  )

export const signerHelperMissing = (): BuildError =>
  refusal('signer-helper-missing')(
    'The Baori presence helper is not installed. Install it at its fixed location, or set BAORI_PRESENCE_HELPER to its absolute path outside the project.',
  )

export const signerHelperExit = (exitCode: number): BuildError =>
  refusal('signer-helper-exit')(
    `The presence helper stopped with exit code ${String(exitCode)}. ${helperFix}`,
  )

export const signerHelperTimeout = (): BuildError =>
  refusal('signer-helper-timeout')(
    'The presence helper waited 60 seconds without your confirmation. Sign again and confirm on your device when it asks.',
  )

export const signerHelperReply = (): BuildError =>
  refusal('signer-helper-reply')(`The presence helper gave a reply Baori cannot read. ${helperFix}`)

export const signerHelperKeyMismatch = (): BuildError =>
  refusal('signer-helper-key-mismatch')(
    `The presence helper signed with another key than the one asked for. Pick the key named in your trust policy in the helper. ${helperFix}`,
  )

export const signerCancelled = (): BuildError =>
  refusal('signer-cancelled')(
    'You cancelled the signature, so nothing was signed or written. Run the command again when you want to sign.',
  )

export const policySendCi = (): BuildError =>
  refusal('policy-send-ci')(
    'baori policy:send does not run in CI: a trust policy is sent by a person. Run it from your own machine.',
  )

export const policySendInsecure = (address: string): BuildError =>
  refusal('policy-send-insecure')(
    `${address} is not https. Pass the runtime address as https://, or a loopback address for a local test.`,
  )

/** The server refused the policy; its own code and sentence say why and what to fix. */
export const policySendRefused = (code: string, sentence: string): BuildError =>
  refusal('policy-send-refused')(
    `The runtime refused the trust policy with ${code}: ${sentence} Fix that, then run baori policy:send again.`,
  )
