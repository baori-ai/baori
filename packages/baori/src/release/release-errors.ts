/**
 * The refusals of baori release that the Egret chain codes do not name: an input the release reads is missing or
 * broken, an agent has no run budget, the bundle is too large, signing failed, or the release did not pass its C8
 * check. Each sentence says the fix and never holds a key, a path outside the project or personal data.
 */
import { BuildError } from '../errors/BuildError.js'
import { egretChainCodes, serverRefusalCodes } from '../seams/errors.js'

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
  'release-ci-production',
  'release-ci-prompt',
  'release-gate-no-image',
  'release-evals-blocked',
] as const

/** The catalog entries of the Egret chain on the laptop: the FR-12 codes, then those of baori release. */
export const laptopCodes: readonly [
  ...typeof egretChainCodes,
  ...typeof serverRefusalCodes,
  ...typeof releaseCodes,
] = [...egretChainCodes, ...serverRefusalCodes, ...releaseCodes]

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

/** A CI run asked to release to production: only a person on a laptop does that (FR-5). */
export function releaseCiProduction(): BuildError {
  return refusal(
    'release-ci-production',
    'Release to production from your own laptop; CI only releases to test.',
  )
}

/** A CI run left a question open: CI cannot answer one (FR-5). */
export function releaseCiPrompt(): BuildError {
  return refusal(
    'release-ci-prompt',
    'Run baori release --ci with every answer given as a flag, or run it on your laptop.',
  )
}

/** A release to a location gate has no signed image to name: baori deploy never recorded one for the environment. */
export function releaseGateNoImage(environment: string): BuildError {
  return refusal(
    'release-gate-no-image',
    `No signed image is recorded for ${environment}, so nothing was sent. Run baori deploy --target aws first, ${again}`,
  )
}

/** An agent's measured score is under its level, or its runs cost more for no better score. */
export function releaseEvalsBlocked(lines: readonly string[]): BuildError {
  return refusal(
    'release-evals-blocked',
    `The evals stop this release. ${lines.map((line) => line.trim()).join(' ')} Then run baori release again.`,
  )
}
