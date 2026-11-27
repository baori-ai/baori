import { BuildError } from '../BuildError.js'

/**
 * The catalog entries of baori deploy. The image checks (tag only, unsigned, wrong key, unreadable signature, payload
 * digest, cosign failed) are retired: baori deploy takes no image, the server builds and checks it.
 */
export const deployCodes = [
  'deploy-no-target',
  'deploy-key-unset',
  'deploy-step-failed',
  'deploy-aws-state',
  'deploy-flag-for-target',
  'deploy-pin-mismatch',
] as const

const deployUsage = 'baori deploy --target server|aws --key <public key> [--estimate]'

export function deployNoTarget(): BuildError {
  return new BuildError(
    'deploy-no-target',
    `baori deploy needs a target, and none was given. Run ${deployUsage}.`,
  )
}

export function deployKeyUnset(): BuildError {
  return new BuildError(
    'deploy-key-unset',
    `baori deploy checks the image against your public key, and no --key was given. There is no default key. Run ${deployUsage}.`,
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
    `${said} Run baori deploy --target aws --credentials env|env:<PREFIX> --account <id> --region <name>, or --target server without them.`,
  )
}

/** The runtime to deploy is not the one this Baori version pins (FR-5). */
export function deployPinMismatch(): BuildError {
  return new BuildError(
    'deploy-pin-mismatch',
    'Deploy only the runtime this Baori version pins. Update Baori, then run baori deploy again.',
  )
}
