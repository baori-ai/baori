/**
 * The refusals of baori release that the Egret chain codes do not name: an input the release reads is missing or
 * broken, an agent has no run budget, the bundle is too large, signing failed, or the release did not pass its C8
 * check. Each sentence says the fix and never holds a key, a path outside the project or personal data.
 */
import { BuildError } from '../errors/BuildError.js'
import { egretChainCodes } from '../seams/errors.js'

/** The catalog entries of baori release beside the Egret chain codes. */
export const releaseCodes = [
  'release-no-trust-policy',
  'release-no-git',
  'release-no-lockfile',
  'release-no-budget',
  'release-input-broken',
  'release-c8-too-large',
  'release-sign-failed',
  'release-check-failed',
] as const

/** The catalog entries of the Egret chain on the laptop: the FR-12 codes, then those of baori release. */
export const laptopCodes: readonly [...typeof egretChainCodes, ...typeof releaseCodes] = [
  ...egretChainCodes,
  ...releaseCodes,
]

/** One code of baori release. */
type ReleaseCode = (typeof releaseCodes)[number]

/** Makes the BuildError of one release code. */
function refusal(code: ReleaseCode, sentence: string): BuildError {
  return new BuildError(code, sentence)
}

const again = 'then run baori release again.'

export function releaseNoTrustPolicy(): BuildError {
  return refusal(
    'release-no-trust-policy',
    `There is no trust policy at .baori/trust/trust-policy.json, so the release cannot name the policy it is signed under. Link this project with Egret's client, which writes it, ${again}`,
  )
}

export function releaseNoGit(): BuildError {
  return refusal(
    'release-no-git',
    `baori release reads the source from git, and this folder has no git commit. Commit the project with git, ${again}`,
  )
}

export function releaseNoLockfile(): BuildError {
  return refusal(
    'release-no-lockfile',
    `A source release names its exact lockfile, and git tracks none in the project folder. Run npm install, commit package-lock.json, ${again}`,
  )
}

export function releaseNoBudget(agent: string): BuildError {
  return refusal(
    'release-no-budget',
    `Agent ${agent} has no money budget per run, and a release states what each agent may spend. Add budget: run: money to its agent.yaml, ${again}`,
  )
}

export function releaseInputBroken(file: string, reason: string): BuildError {
  return refusal(
    'release-input-broken',
    `${file} cannot be read: ${reason}. Restore or rewrite ${file}, ${again}`,
  )
}

export function releaseTooLarge(bytes: number): BuildError {
  return refusal(
    'release-c8-too-large',
    `The release bundle would be ${String(bytes)} bytes, over the 1 MiB a bundle may hold. Remove agents or rules from the project, ${again}`,
  )
}

export function releaseSignFailed(reason: string): BuildError {
  return refusal(
    'release-sign-failed',
    `Signing the release failed: ${reason}. Check the signer chosen by --sign, ${again}`,
  )
}

export function releaseCheckFailed(reason: string): BuildError {
  return refusal(
    'release-check-failed',
    `The release did not pass its C8 check, so nothing was kept: ${reason}. Fix what it names, ${again}`,
  )
}
