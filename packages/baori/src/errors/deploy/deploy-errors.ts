import { BuildError } from '../BuildError.js'

/**
 * The catalog entries of baori deploy. The image checks (tag only, unsigned, wrong key, unreadable signature, payload
 * digest, cosign failed) are retired: baori deploy takes no image, the server builds and checks it.
 */
export const deployCodes = [
  'deploy-no-target',
  'deploy-step-failed',
  'deploy-aws-state',
  'deploy-flag-for-target',
  'deploy-pin-mismatch',
  'deploy-prerequisite',
  'deploy-image-fields',
  'deploy-image-link',
  'deploy-image-secret',
] as const

const deployUsage =
  'baori deploy --target server|aws|azure|gcp|digitalocean --to <runtime address> [--estimate]'

export function deployNoTarget(): BuildError {
  return new BuildError(
    'deploy-no-target',
    `baori deploy needs a target, and none was given. Run ${deployUsage}.`,
  )
}

/** A failed step of baori deploy: which step, its named code, what it said and how to recover. */
export interface FailedStep {
  readonly step: string
  readonly code: string
  readonly said: string
  readonly recover: string
}

/** A deploy step that failed: which step, its named code, what it said and how to recover. */
export function deployStepFailed({ step, code, said, recover }: FailedStep): BuildError {
  return new BuildError(
    'deploy-step-failed',
    `baori deploy stopped at the step "${step}" (${code}): ${said}. ${recover}`,
  )
}

/** --state given with --target aws: AWS keeps what deploy made in the account, never in a local file. */
export function deployAwsState(): BuildError {
  return new BuildError(
    'deploy-aws-state',
    'baori deploy --target aws keeps no local state file: what it made lives in your AWS account, tagged with the environment. Drop --state, which only --target server reads.',
  )
}

/** A flag the target needs is missing, or a flag was given to a target that does not read it. */
export function deployFlagForTarget(flag: string, target: string, needed: boolean): BuildError {
  const said = needed
    ? `baori deploy --target ${target} needs --${flag}, and none was given.`
    : `baori deploy --target ${target} does not read --${flag}, so it is refused rather than dropped.`
  return new BuildError(
    'deploy-flag-for-target',
    `${said} Run baori deploy --target aws|gcp --credentials env|env:<PREFIX> --account <id> --region <name>, --target azure|digitalocean with --region and an optional --account, or --target server without them.`,
  )
}

/** The runtime to deploy is not the one this Baori version pins (FR-5). */
export function deployPinMismatch(): BuildError {
  return new BuildError(
    'deploy-pin-mismatch',
    'Deploy only the runtime this Baori version pins. Update Baori, then run baori deploy again.',
  )
}

/** Something an agent image deploy needs before it builds, pushes or changes anything is missing: one sentence. */
export function deployPrerequisite(missing: string, fix: string, target = 'aws'): BuildError {
  return new BuildError(
    'deploy-prerequisite',
    `baori deploy --target ${target} needs ${missing}, and it is not there. ${fix} Nothing was built, pushed or changed.`,
  )
}

/** A compiled file the agent image carries holds more than names and endpoints; the value is never printed. */
export function imageHoldsFields(file: string, places: readonly string[]): BuildError {
  return new BuildError(
    'deploy-image-fields',
    `The agent image was not built: ${file} holds fields outside the names and endpoints its schema allows (${places.join(', ')}). Keep secret values in env() reads, run baori build again, then deploy again.`,
  )
}

/** A symbolic link under .baori: the image build copies no link and follows none, so a link never carries a file in. */
export function imageHoldsLink(file: string): BuildError {
  return new BuildError(
    'deploy-image-link',
    `The agent image was not built: ${file} is a symbolic link, and the image carries no link under .baori. Remove the link, run baori build again, then deploy again.`,
  )
}
