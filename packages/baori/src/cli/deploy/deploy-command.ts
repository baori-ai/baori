import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import {
  deployAwsState,
  deployFlagForTarget,
  deployKeyUnset,
  deployNoTarget,
} from '../../errors/deploy/deploy-errors.js'
import { runTool, type ToolResult } from '../build/image/run-tool.js'
import type { Io } from '../io.js'
import { answered, report, secretsOf } from './go-result.js'
import type { DeployFlags } from './deploy-flags.js'

/** How the Go deploy command (runtime/cmd/deploy) is run: its arguments, giving its output. */
export type RunDeploy = (args: readonly string[]) => Promise<ToolResult>

const runtimeFolder = fileURLToPath(new URL('../../../../../runtime', import.meta.url))

/** The real seam: go run ./cmd/deploy in Baori's runtime folder. */
export const goDeploy: RunDeploy = (args) =>
  runTool('go', { args: ['run', './cmd/deploy', ...args], cwd: runtimeFolder })

/** The seams baori deploy runs through: the Go command and the environment. */
export interface DeploySeams {
  readonly runDeploy?: RunDeploy
  readonly env?: ((name: string) => string | undefined) | undefined
}

interface GoCall {
  readonly flags: DeployFlags
  readonly io: Io
  readonly key: string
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
function argsOf({ flags, io, key }: GoCall): string[] {
  const args = [
    '--target',
    String(flags.target),
    '--key',
    resolve(key),
    '--environment',
    flags.environment,
  ]
  if (flags.target === 'aws')
    args.push('--account', String(flags.account), '--region', String(flags.region))
  else args.push('--state', resolve(flags.state ?? join(io.cwd, '.baori', 'deploy', 'state.json')))
  if (flags.company !== undefined) args.push('--company', flags.company)
  if (flags.credentials !== undefined) args.push('--credentials', flags.credentials)
  if (flags.estimate) args.push('--estimate')
  return args
}

/**
 * baori deploy: runs the Go deploy command for a target with the customer's own credentials, without Egret. It
 * refuses before any change when no target or no key is given; --estimate prints the cost estimate. No secret is
 * printed.
 */
export async function deployCommand(
  flags: DeployFlags,
  io: Io,
  seams: DeploySeams = {},
): Promise<number> {
  if (flags.target === undefined) throw deployNoTarget()
  if (flags.key === undefined) throw deployKeyUnset()
  checkTargetFlags(flags)
  const ran = await (seams.runDeploy ?? goDeploy)(argsOf({ flags, io, key: flags.key }))
  report(answered(ran, secretsOf(flags, seams)), flags, io)
  return 0
}
