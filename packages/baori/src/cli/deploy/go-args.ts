import { join, resolve } from 'node:path'

import { projectNameOf } from '../../release/identity.js'
import type { Io } from '../io.js'
import type { DeployFlags } from './deploy-flags.js'
import { scalingArgs } from './estimate-scaling.js'
import { imageTargetOf } from './image-targets.js'

/** What the Go deploy's arguments are built from: the flags, where it runs and any first policy digest. */
interface GoCall {
  readonly flags: DeployFlags
  readonly io: Io
  readonly firstPolicyDigest?: string | undefined
}

/**
 * The Go deploy command's arguments (runtime/cmd/deploy), per target: --credentials goes through
 * unchanged, as a reference (env or env:<PREFIX>), never a value; --region and any --account for
 * an agent image target; --state for server alone. --owner is the project's name, the owner of an
 * environment that names no --application.
 */
export function goArgsOf({ flags, io, firstPolicyDigest }: GoCall): string[] {
  const args = ['--target', String(flags.target), '--environment', flags.environment]
  if (imageTargetOf(flags.target) === undefined)
    args.push('--state', resolve(flags.state ?? join(io.cwd, '.baori', 'deploy', 'state.json')))
  for (const flag of ['account', 'region', 'company', 'application'] as const) {
    const value = flags[flag]
    if (value !== undefined) args.push(`--${flag}`, value)
  }
  args.push('--owner', projectNameOf(io.cwd))
  if (flags.claimEnvironment === true) args.push('--claim-environment')
  if (flags.credentials !== undefined) args.push('--credentials', flags.credentials)
  if (firstPolicyDigest !== undefined) args.push('--first-policy-digest', firstPolicyDigest)
  if (flags.remove === true) args.push('--remove')
  if (flags.estimate) args.push('--estimate', ...scalingArgs(flags))
  return args
}
