import { BuildError } from '../BuildError.js'
import type { CatalogCode } from '../codes.js'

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
  'deploy-bad-limits',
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

/** Why the server set-up (baori deploy and the baori/deploy library) stopped. */
export type SetUpFailure =
  'no-runner' | 'missing-answers' | 'unknown-option' | 'bad-limits' | 'step-failed'

/** What a set-up failure carries besides its sentence: the kind, the failed step and code, and any missing answers. */
interface SetUpDetails {
  readonly failure: SetUpFailure
  readonly step?: string | undefined
  readonly failedCode?: string | undefined
  readonly missing?: readonly string[]
}

/**
 * A set-up that stopped, typed so a library caller can show it and call again: the kind of failure, the step that
 * failed with the code it named, and every missing answer. It never holds a credential or an enrolment code.
 */
export class DeploySetUpError extends BuildError {
  readonly failure: SetUpFailure
  readonly step: string | undefined
  readonly failedCode: string | undefined
  readonly missing: readonly string[]

  constructor(code: CatalogCode, message: string, details: SetUpDetails) {
    super(code, message)
    this.failure = details.failure
    this.step = details.step
    this.failedCode = details.failedCode
    this.missing = details.missing ?? []
  }
}

/** A deploy step that failed: which step, its named code, what it said and how to recover. */
export function deployStepFailed({ step, code, said, recover }: FailedStep): DeploySetUpError {
  return new DeploySetUpError(
    'deploy-step-failed',
    `baori deploy stopped at the step "${step}" (${code}): ${said}. ${recover}`,
    { failure: 'step-failed', step, failedCode: code },
  )
}

/** The set-up was called with no Go deploy runner: nothing was checked, sent or installed. */
export function deployNoRunner(): DeploySetUpError {
  return new DeploySetUpError(
    'deploy-prerequisite',
    "The server set-up needs a Go deploy runner, and none was given. Pass a function that runs Baori's deploy program (runtime/cmd/deploy) with the arguments it is given as the second argument of setUpServer. Nothing was checked, sent or installed.",
    { failure: 'no-runner' },
  )
}

/** One answer the set-up needs and was not given: its option name and what it is. */
export interface MissingAnswer {
  readonly option: string
  readonly what: string
}

/** Every answer the set-up needs and was not given, said at once, before any network step. It never asks. */
export function deployMissingAnswers(missing: readonly MissingAnswer[]): DeploySetUpError {
  const said = missing.map((one) => `${one.option} (${one.what})`).join(', ')
  return new DeploySetUpError(
    'deploy-flag-for-target',
    `The server set-up needs answers it was not given: ${said}. Give each in the options and call it again. Nothing was checked, sent or installed.`,
    { failure: 'missing-answers', missing: missing.map((one) => one.option) },
  )
}

/** An option the set-up does not read, refused rather than dropped, so no option can stand in for the release key. */
export function deployUnknownOption(names: readonly string[]): DeploySetUpError {
  return new DeploySetUpError(
    'deploy-flag-for-target',
    `The server set-up does not read the option ${names.join(', ')}, so it is refused rather than dropped. Remove it and call again: the runtime and the release key always come from this Baori version.`,
    { failure: 'unknown-option' },
  )
}

/** The plan limits asked for are not whole numbers above zero, or maxEnvironments is missing: refused before anything is written. */
export function deployBadLimits(what: string): DeploySetUpError {
  return new DeploySetUpError(
    'deploy-bad-limits',
    `The plan limits cannot be used: ${what}. Give maxEnvironments as a whole number above zero and, if you want one, maxRunsPerDay as a whole number above zero, then call again. Nothing was checked, written, sent or installed.`,
    { failure: 'bad-limits' },
  )
}

/** The runtime pin this Baori version ships does not pass the release key check, or a runner offered another runtime. */
export function deployPinRefused(said: string): DeploySetUpError {
  return new DeploySetUpError(
    'deploy-pin-mismatch',
    `The server set-up stopped at the step "check the runtime pin": ${said}. Deploy only the runtime this Baori version pins: update Baori, then call the set-up again. Nothing was installed.`,
    { failure: 'step-failed', step: 'check the runtime pin', failedCode: 'deploy-pin-mismatch' },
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
