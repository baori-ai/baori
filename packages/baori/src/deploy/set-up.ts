/**
 * The server set-up behind baori/deploy and baori deploy: the same ordered steps (target choice, the agent image
 * preflight, the runtime install or update through the injected Go runner, then the first trust policy), with the
 * runtime pin checked on every path. It takes a plain options object, never prompts, never ends the process and
 * returns a typed result; every failure is a DeploySetUpError or the sentence of the step that refused.
 */
import type { PolicyLimits } from '@baori/signer'

import { readEnvironment } from '../config.js'
import type { DeploySeams } from '../cli/deploy/deploy-command.js'
import { firstPolicyOf } from '../cli/deploy/first-policy.js'
import { goArgsOf } from '../cli/deploy/go-args.js'
import { answered, report, secretsOf } from '../cli/deploy/go-result.js'
import { deployAwsImage } from '../cli/deploy/image/aws-image.js'
import { preflight } from '../cli/deploy/image/aws-prereq.js'
import { imageTargetOf } from '../cli/deploy/image-targets.js'
import { scrub } from '../cli/deploy/steps.js'
import type { Io } from '../cli/io.js'
import { checkedRuntime, type ShippedPin } from './runtime-pin.js'
import { checked } from './set-up-answers.js'
import type { GoRunner, SetUpOptions, SetUpResult } from './set-up-options.js'
import { dropAndHandBack, enrol, offeredRuntime, pinnedRunner, type Run } from './set-up-runner.js'

export type { GoRunner, SetUpOptions, SetUpResult } from './set-up-options.js'

/** The cost estimate: one Go call that changes nothing. */
async function estimated({ flags, io, seams, secrets }: Run): Promise<SetUpResult> {
  const said = answered(await (seams.runDeploy as GoRunner)(goArgsOf({ flags, io })), secrets)
  report(said, flags, io)
  return {
    kind: 'estimate',
    line: scrub(said.estimate?.line ?? '', secrets),
    basis: (said.estimate?.basis ?? []).map((one) => scrub(one, secrets)),
  }
}

const same = (a: PolicyLimits | undefined, b: PolicyLimits): boolean =>
  a?.maxEnvironments === b.maxEnvironments && a.maxRunsPerDay === b.maxRunsPerDay

function describe(limits: PolicyLimits | undefined): string {
  if (limits === undefined) return 'no limits'
  const runs =
    limits.maxRunsPerDay === undefined ? '' : ` and ${String(limits.maxRunsPerDay)} runs a day`
  return `${String(limits.maxEnvironments)} environments${runs}`
}

/** Whether the policy in force carries the limits asked for; when it does not, one warning names both. */
function limitsApplied(
  { flags, io }: Run,
  policy: Awaited<ReturnType<typeof firstPolicyOf>>,
  enrolledNow: boolean,
): { limitsApplied?: boolean } {
  const asked = flags.limits
  if (asked === undefined) return {}
  const otherHeld = policy.made && !enrolledNow
  const applied = !otherHeld && same(policy.limits, asked)
  if (!applied) {
    const has = otherHeld ? 'limits we cannot see' : describe(policy.limits)
    io.err(
      `The trust policy already in force was kept as it is. It has ${has}, not the ${describe(asked)} you asked for. Remove the limits, or sign a new trust policy, to change them.`,
    )
  }
  return { limitsApplied: applied }
}

/** The install on any target: the image preflight, the runner's runtime checked against the pin, then the install. */
async function installed(run: Run, checkPin: () => Promise<void>): Promise<SetUpResult> {
  const { flags, io, seams, secrets } = run
  const image = imageTargetOf(flags.target) !== undefined
  if (image) await preflight(flags, io, seams)
  await checkPin()
  const policy = await firstPolicyOf(flags, io, seams)
  const result = image
    ? await deployAwsImage({
        flags,
        io,
        seams,
        argsOf: (firstPolicyDigest) => goArgsOf({ flags, io, firstPolicyDigest }),
        firstPolicyDigest: policy.digest,
      })
    : answered(
        await (seams.runDeploy as GoRunner)(
          goArgsOf({ flags, io, firstPolicyDigest: policy.digest }),
        ),
        secrets,
      )
  report(result, flags, io)
  const said = await enrol(run, policy)
  const done = {
    ...limitsApplied(run, policy, said !== undefined),
    target: String(flags.target),
    environment: flags.environment,
    digest: scrub(result.digest, secrets),
    kept: (result.kept ?? []).map((one) => scrub(one, secrets)),
  }
  return said === undefined
    ? { kind: 'already-enrolled', ...done }
    : { kind: 'enrolled', ...done, said: scrub(said, secrets) }
}

/** The set-up with the shipped pin given: baori/deploy passes the files it ships, and nothing else does. */
export async function runSetUp(
  options: SetUpOptions,
  runner: GoRunner | undefined,
  shipped: () => ShippedPin,
): Promise<SetUpResult> {
  const { flags, runner: run } = checked(options, runner)
  const env = options.env ?? readEnvironment
  const secrets = [...secretsOf(flags, { env }), options.enrolmentCode]
  const hide = (say?: (line: string) => void) => (line: string) => {
    say?.(scrub(line, secrets))
  }
  const io: Io = {
    cwd: options.root ?? process.cwd(),
    out: hide(options.say),
    err: hide(options.warn),
  }
  try {
    const runtime = checkedRuntime(shipped())
    const seams: DeploySeams = {
      ...options,
      env,
      runDeploy: pinnedRunner(run, runtime),
      interrupt: options.interrupt ?? dropAndHandBack,
    }
    const set = { flags, io, seams, secrets }
    const checkPin = () => offeredRuntime(run, goArgsOf({ flags, io }), runtime)
    return await (flags.estimate ? estimated(set) : installed(set, checkPin))
  } catch (error) {
    if (error instanceof Error) error.message = scrub(error.message, secrets)
    throw error
  }
}
