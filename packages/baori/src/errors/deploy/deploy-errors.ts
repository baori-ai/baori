import { BuildError } from '../BuildError.js'

/** The catalog entries of baori ship and baori deploy. */
export const deployCodes = [
  'ship-no-sign-key',
  'ship-no-egret',
  'ship-step-failed',
  'deploy-no-target',
  'deploy-key-unset',
  'deploy-tag-only',
  'deploy-unsigned',
  'deploy-wrong-key',
  'deploy-step-failed',
  'deploy-aws-state',
  'deploy-flag-for-target',
  'deploy-signature-unreadable',
  'deploy-payload-digest',
  'deploy-cosign-failed',
] as const

const shipUsage =
  'baori ship --sign-key <cosign key> [--repository <registry/name>] [--environment <name>] [--dry-run]'
const deployUsage =
  'baori deploy --target server --image <repository@sha256:...> --payload <file> --signature <file> --key <public key>'

export function shipNoSignKey(): BuildError {
  return new BuildError(
    'ship-no-sign-key',
    `baori ship signs the image with your key, and no --sign-key was given. Run ${shipUsage}.`,
  )
}

export function shipNoEgret(): BuildError {
  return new BuildError(
    'ship-no-egret',
    'baori ship hands the release to Egret, and BAORI_EGRET_URL or BAORI_EGRET_KEY is not set. Set both, or run baori ship --dry-run to see what would be sent.',
  )
}

/** A ship step that failed: which step, what it said, and how to recover. A rerun is safe. */
export function shipStepFailed(step: string, said: string, recover: string): BuildError {
  return new BuildError(
    'ship-step-failed',
    `baori ship stopped at the step "${step}": ${said}. ${recover} Running baori ship again is safe.`,
  )
}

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

export function deployTagOnly(image: string): BuildError {
  return new BuildError(
    'deploy-tag-only',
    `${image || 'The image'} is not named by digest, so it is refused. Name it repository@sha256:<64 hex>, as baori ship prints it.`,
  )
}

export function deployUnsigned(image: string): BuildError {
  return new BuildError(
    'deploy-unsigned',
    `${image} has no signed payload and signature, so it is refused before any change. Run baori ship to sign it with your key, then pass --payload and --signature.`,
  )
}

export function deployWrongKey(image: string): BuildError {
  return new BuildError(
    'deploy-wrong-key',
    `${image} is not signed with the key given by --key, so it is refused before any change. Give the public key beside the key that signed it, or sign it again.`,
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

/** The signature file is neither a cosign bundle holding a signature nor a base64 signature. */
export function deploySignatureUnreadable(image: string): BuildError {
  return new BuildError(
    'deploy-signature-unreadable',
    `The signature given for ${image} is neither a cosign bundle nor a base64 signature, so it is refused before any change. Give --signature the bundle baori ship wrote.`,
  )
}

/** The signed payload does not name the image's digest. */
export function deployPayloadDigest(image: string): BuildError {
  return new BuildError(
    'deploy-payload-digest',
    `The payload given for ${image} does not name its digest, so it is refused before any change. Give --payload the payload baori ship wrote for this image.`,
  )
}

/** cosign could not be run, or failed for a reason other than the signature. */
export function deployCosignFailed(said: string): BuildError {
  return new BuildError(
    'deploy-cosign-failed',
    `baori deploy checks the signature with cosign, and cosign did not run to an answer: ${said}. Install cosign 3 or check that it runs, then run baori deploy again.`,
  )
}
