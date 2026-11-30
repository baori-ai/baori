/** What the server set-up wraps around the injected runner and the policy upload: the pin guard, the interrupt and the enrolment. */
import type { DeploySeams } from '../cli/deploy/deploy-command.js'
import type { DeployFlags } from '../cli/deploy/deploy-flags.js'
import { dropMade, type firstPolicyOf } from '../cli/deploy/first-policy.js'
import { sendFirstPolicy } from '../cli/deploy/first-send.js'
import type { OnInterrupt } from '../cli/deploy/image/aws-redact.js'
import { rerunOf } from '../cli/deploy/rerun.js'
import type { Io } from '../cli/io.js'
import { deployPinRefused, deployStepFailed } from '../errors/deploy/deploy-errors.js'
import type { GoRunner } from './set-up-options.js'

/**
 * The default interrupt seam of the library: on Ctrl-C or a terminate signal it drops the temporary files and hands
 * the signal back to the caller's own handlers, or to Node's default when there is none. It never calls exit.
 */
export const dropAndHandBack: OnInterrupt = (drop) => {
  const handler = (signal: NodeJS.Signals): void => {
    drop()
    stop()
    if (process.listenerCount(signal) === 0) process.kill(process.pid, signal)
  }
  const stop = (): void => {
    process.off('SIGINT', handler)
    process.off('SIGTERM', handler)
  }
  process.once('SIGINT', handler)
  process.once('SIGTERM', handler)
  return stop
}

/** The pin a --print-pin answer names, or undefined when the answer does not parse or names none. */
function printedPin(stdout: string): string | undefined {
  try {
    const said = JSON.parse(stdout.trim().split('\n').at(-1) ?? '') as {
      ok?: unknown
      pin?: unknown
    }
    return said.ok === true && typeof said.pin === 'string' ? said.pin : undefined
  } catch {
    return undefined
  }
}

const offeredOther = 'the runner offered a runtime that is not the one runtime-pin.json names'

/**
 * Asks the runner which runtime it installs, before any install on every target, and refuses an answer that names
 * another runtime, does not parse or names none. An unfilled shipped pin (runtime undefined) asks nothing.
 */
export async function offeredRuntime(
  runner: GoRunner,
  args: readonly string[],
  runtime: string | undefined,
): Promise<void> {
  if (runtime === undefined) return
  let ran: Awaited<ReturnType<GoRunner>>
  try {
    ran = await runner([...args, '--print-pin'])
  } catch (error) {
    throw deployPinRefused(`the runner gave no answer to --print-pin (${(error as Error).message})`)
  }
  const pin = printedPin(ran.stdout)
  if (pin === runtime) return
  throw deployPinRefused(
    pin === undefined ? 'the runner did not print the runtime pin it installs' : offeredOther,
  )
}

/** A runner whose printed runtime pin must be the one the shipped pin names; any other is refused before a build. */
export function pinnedRunner(runner: GoRunner, runtime: string | undefined): GoRunner {
  if (runtime === undefined) return runner
  return async (args) => {
    const ran = await runner(args)
    if (!args.includes('--print-pin') || printedPin(ran.stdout) === runtime) return ran
    const refusal = {
      ok: false,
      step: 'check the runtime pin',
      code: 'deploy-pin-mismatch',
      message: offeredOther,
      recover: 'Run the deploy program of this Baori version, then run the set-up again.',
      digest: '',
    }
    return { stdout: `${JSON.stringify(refusal)}\n`, stderr: '', code: 2 }
  }
}

export interface Run {
  readonly flags: DeployFlags
  readonly io: Io
  readonly seams: DeploySeams
  readonly secrets: readonly (string | undefined)[]
}

/** Sends the first policy after the install; a failure names the step and the call to make again, which resumes. */
export async function enrol(
  { flags, io, seams }: Run,
  policy: Awaited<ReturnType<typeof firstPolicyOf>>,
): Promise<string | undefined> {
  const already = 'this runtime already holds a trust policy, so only the runtime was updated'
  if (policy.sequence !== 1) {
    io.out(already)
    return undefined
  }
  try {
    const sent = await sendFirstPolicy({
      to: String(flags.to),
      policy,
      root: io.cwd,
      send: seams.fetch ?? fetch,
      now: seams.clock ?? (() => new Date()),
    })
    if (sent.kind === 'kept') {
      io.out(sent.said)
      return sent.said
    }
    if (policy.made) await dropMade(io.cwd)
    io.out(already)
    return undefined
  } catch (error) {
    throw deployStepFailed({
      step: 'send the first trust policy',
      code: 'first-policy-not-sent',
      said: (error as Error).message,
      recover: `The runtime is installed. Run ${rerunOf(flags)} again: it sends the same policy.`,
    })
  }
}
