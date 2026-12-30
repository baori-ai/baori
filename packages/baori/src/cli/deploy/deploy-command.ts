import { DeploySetUpError, setUpServer } from '../../deploy.js'
import { badFlag } from '../../errors/cli.js'
import { deployNoTarget } from '../../errors/deploy/deploy-errors.js'
import { gitAt, type Git } from '../../release/source/git.js'
import { refuseTrackedCases } from '../../release/source/source-archive.js'
import type { BuildImage } from '../build/image/docker.js'
import type { SignImage } from '../build/image/cosign.js'
import type { RunTool } from '../build/image/run-tool.js'
import type { Io } from '../io.js'
import type { DeployFlags } from './deploy-flags.js'
import type { FirstPolicySeams } from './first-policy.js'
import { goDeploy, type RunDeploy } from './go-runner.js'
import { dropOnSignal, type OnInterrupt } from './image/aws-redact.js'
import { checkTargetFlags } from './image/cloud-image.js'
import { reportImages } from './release/images.js'
import { removeEnvironment } from './release/remove.js'

export { goDeploy, type RunDeploy } from './go-runner.js'

/** The seams baori deploy runs through: the Go command and the environment. */
export interface DeploySeams extends FirstPolicySeams {
  readonly runDeploy?: RunDeploy
  readonly env?: ((name: string) => string | undefined) | undefined
  readonly fetch?: typeof fetch
  /** Builds the agent image (an agent image target); the real one runs docker. */
  readonly buildImage?: BuildImage
  /** Signs the pushed agent image (an agent image target); the real one runs cosign. */
  readonly signImage?: SignImage
  /** Finds out whether docker and cosign run; the real one spawns them. */
  readonly tool?: RunTool
  /** The git of the project folder; the real one runs the local git binary. */
  readonly git?: Git
  /** Drops the temporary payload and signature on an interrupt. */
  readonly interrupt?: OnInterrupt
}

const presenceUsage =
  'baori deploy --target server|aws --to https://<your runtime address> --presence-key <public key file>'

/** The seams of baori deploy the library takes; the other CLI seams (the guard, release, cases) stay here. */
const deploySeams = [
  'env',
  'fetch',
  'buildImage',
  'signImage',
  'tool',
  'presence',
  'clock',
  'random',
] as const

/** The seams given, as the library's options take them: only the deploy ones a test or the terminal set. */
function seamsOf(seams: DeploySeams): Record<string, unknown> {
  return Object.fromEntries(
    deploySeams.flatMap((name) => (seams[name] === undefined ? [] : [[name, seams[name]]])),
  )
}

/** The flags given, as the library's options take them. */
function answersOf(flags: DeployFlags): Record<string, unknown> {
  return Object.fromEntries(Object.entries(flags).filter(([, value]) => value !== undefined))
}

/** The refusals that come before any set-up: no target, a bad target flag, no address, a saved case tracked by git. */
function refuseBeforeSetUp(flags: DeployFlags, io: Io, seams: DeploySeams): void {
  if (flags.target === undefined) throw deployNoTarget()
  checkTargetFlags(flags)
  if (flags.remove === true || flags.images === true) return
  if (!flags.estimate && flags.to === undefined)
    throw badFlag(
      'baori deploy needs --to, the address of your runtime',
      'baori deploy --to https://<your runtime address>',
    )
  refuseTrackedCases(seams.git ?? gitAt(io.cwd))
}

/**
 * baori deploy: the terminal adapter of baori/deploy. It reads the flags, refuses a missing target, target flag or
 * address in the same order and words as before, injects the CLI's own runner, and prints through the terminal.
 * The set-up itself (the pin check, the install with the customer's own credentials, the first trust policy and a
 * rerun that resumes it) is setUpServer, the same function a library caller gets. --estimate prints the cost
 * estimate. A kept agent image goes back with baori rollback --target (AF-D122, AF-D164). --remove takes the
 * environment away (release/remove.ts), and --images says which images are needed (release/images.ts). No secret is printed.
 */
export async function deployCommand(
  flags: DeployFlags,
  io: Io,
  seams: DeploySeams = {},
): Promise<number> {
  refuseBeforeSetUp(flags, io, seams)
  if (flags.images === true) return reportImages(flags, io, seams)
  if (flags.remove === true) return removeEnvironment(flags, io, seams)
  try {
    await setUpServer(
      {
        ...answersOf(flags),
        ...seamsOf(seams),
        interrupt: seams.interrupt ?? dropOnSignal,
        root: io.cwd,
        say: io.out,
        warn: io.err,
      },
      seams.runDeploy ?? goDeploy,
    )
  } catch (error) {
    if (error instanceof DeploySetUpError && error.missing.includes('presenceKey'))
      throw badFlag('baori deploy needs --presence-key for the first trust policy', presenceUsage)
    throw error
  }
  return 0
}
