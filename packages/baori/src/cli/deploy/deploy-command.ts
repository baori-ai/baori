import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import {
  deployAwsState,
  deployFlagForTarget,
  deployNoTarget,
  deployStepFailed,
} from '../../errors/deploy/deploy-errors.js'
import { runTool, type ToolResult } from '../build/image/run-tool.js'
import type { Io } from '../io.js'
import { answered, report, secretsOf } from './go-result.js'
import type { DeployFlags } from './deploy-flags.js'
import { badFlag } from '../../errors/cli.js'
import { dropMade, firstPolicyOf, type FirstPolicySeams } from './first-policy.js'
import { sendFirstPolicy } from './first-send.js'
import { shellWord } from './shell-word.js'

/** How the Go deploy command (runtime/cmd/deploy) is run: its arguments, giving its output. */
export type RunDeploy = (args: readonly string[]) => Promise<ToolResult>

const runtimeFolder = fileURLToPath(new URL('../../../../../runtime', import.meta.url))

/** The real seam: go run ./cmd/deploy in Baori's runtime folder. */
export const goDeploy: RunDeploy = (args) =>
  runTool('go', { args: ['run', './cmd/deploy', ...args], cwd: runtimeFolder })

/** The seams baori deploy runs through: the Go command and the environment. */
export interface DeploySeams extends FirstPolicySeams {
  readonly runDeploy?: RunDeploy
  readonly env?: ((name: string) => string | undefined) | undefined
  readonly fetch?: typeof fetch
}

interface GoCall {
  readonly flags: DeployFlags
  readonly io: Io
  readonly firstPolicyDigest?: string
}

/** The flags only --target aws reads. */
const awsOnly = ['account', 'region'] as const

/**
 * Refuses, before anything is signed, checked or sent, the flags the target cannot take: --state
 * with aws, which keeps no local file; --account or --region missing for aws, or given to another
 * target.
 */
function checkTargetFlags(flags: DeployFlags): void {
  const target = String(flags.target)
  if (target === 'aws') {
    if (flags.state !== undefined) throw deployAwsState()
    for (const flag of awsOnly)
      if (flags[flag] === undefined) throw deployFlagForTarget(flag, target, true)
    return
  }
  for (const flag of awsOnly)
    if (flags[flag] !== undefined) throw deployFlagForTarget(flag, target, false)
}

/**
 * The Go deploy command's arguments (runtime/cmd/deploy), per target: --credentials goes through
 * unchanged, as a reference (env or env:<PREFIX> for aws), never a value; --account and --region
 * for aws; --state for server alone.
 */
function argsOf({ flags, io, firstPolicyDigest }: GoCall): string[] {
  const args = ['--target', String(flags.target), '--environment', flags.environment]
  if (flags.target === 'aws')
    args.push('--account', String(flags.account), '--region', String(flags.region))
  else args.push('--state', resolve(flags.state ?? join(io.cwd, '.baori', 'deploy', 'state.json')))
  if (flags.company !== undefined) args.push('--company', flags.company)
  if (flags.credentials !== undefined) args.push('--credentials', flags.credentials)
  if (firstPolicyDigest !== undefined) args.push('--first-policy-digest', firstPolicyDigest)
  if (flags.estimate) args.push('--estimate')
  return args
}

/** The command to run again after the first policy could not be sent: references and paths only, no secret, each
 * value one shell word. */
function rerunOf(flags: DeployFlags): string {
  const parts = [
    'baori deploy',
    `--target ${shellWord(String(flags.target))}`,
    `--environment ${shellWord(flags.environment)}`,
  ]
  for (const [name, value] of [
    ['to', flags.to],
    ['company', flags.company],
    ['credentials', flags.credentials],
    ['account', flags.account],
    ['region', flags.region],
    ['state', flags.state],
  ] as const)
    if (value !== undefined) parts.push(`--${name} ${shellWord(value)}`)
  return parts.join(' ')
}

/** Sends the first policy after the install; a failure names the command to run again, which resumes here. */
interface Enrol {
  readonly flags: DeployFlags
  readonly io: Io
  readonly seams: DeploySeams
  readonly policy: Awaited<ReturnType<typeof firstPolicyOf>>
}

async function enrol({ flags, io, seams, policy }: Enrol): Promise<void> {
  if (policy.sequence !== 1) {
    io.out('this runtime already holds a trust policy, so only the runtime was updated')
    return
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
      return
    }
    if (policy.made) await dropMade(io.cwd)
    io.out('this runtime already holds a trust policy, so only the runtime was updated')
  } catch (error) {
    throw deployStepFailed({
      step: 'send the first trust policy',
      code: 'first-policy-not-sent',
      said: (error as Error).message,
      recover: `The runtime is installed. Run ${rerunOf(flags)} again: it sends the same policy.`,
    })
  }
}

/**
 * baori deploy: installs the pinned runtime with the customer's own credentials, without Egret, then sends the first
 * trust policy (built here with the presence key, only its digest goes to the install) to the new runtime. A rerun
 * updates the runtime and resumes the policy upload; it never makes a second policy. It refuses before any change
 * when no target or address is given; --estimate prints the cost estimate. No secret is printed.
 */
export async function deployCommand(
  flags: DeployFlags,
  io: Io,
  seams: DeploySeams = {},
): Promise<number> {
  if (flags.target === undefined) throw deployNoTarget()
  checkTargetFlags(flags)
  const run = seams.runDeploy ?? goDeploy
  if (flags.estimate) {
    report(answered(await run(argsOf({ flags, io })), secretsOf(flags, seams)), flags, io)
    return 0
  }
  if (flags.to === undefined)
    throw badFlag(
      'baori deploy needs --to, the address of your runtime',
      'baori deploy --to https://<your runtime address>',
    )
  const policy = await firstPolicyOf(flags, io, seams)
  const ran = await run(argsOf({ flags, io, firstPolicyDigest: policy.digest }))
  report(answered(ran, secretsOf(flags, seams)), flags, io)
  await enrol({ flags, io, seams, policy })
  return 0
}
