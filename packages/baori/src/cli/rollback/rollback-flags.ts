import { badFlag } from '../../errors/cli.js'
import { keptRollbackUsage, type KeptRollback } from '../deploy/release/rollback-kept.js'
import { strictly, text } from '../release/release-flags.js'

/**
 * The flags of baori rollback: the environment and, optionally, the release to go back to on the signed road; or,
 * with --target, the kept agent image to redeploy and that cloud's flags.
 */
export interface RollbackFlags {
  readonly environment: string
  readonly to?: string
  readonly kept?: KeptRollback
}

/** The usage of baori rollback, for its refusals and its help. */
export const rollbackUsage: string =
  'baori rollback [--env <name>] [--to <release digest>], or ' + keptRollbackUsage

const options = {
  env: { type: 'string' },
  to: { type: 'string' },
  target: { type: 'string' },
  digest: { type: 'string' },
  account: { type: 'string' },
  region: { type: 'string' },
  application: { type: 'string' },
  credentials: { type: 'string' },
  'sign-key': { type: 'string' },
} as const

const imageOnly = ['digest', 'account', 'region', 'application', 'credentials', 'sign-key'] as const

/** The kept image road's flags; each goes with --target, and --to names a release of the other road. */
function keptOf(values: Record<string, unknown>, environment: string): KeptRollback | undefined {
  const target = text(values.target)
  if (target === undefined) {
    const stray = imageOnly.find((name) => values[name] !== undefined)
    if (stray !== undefined)
      throw badFlag(
        `--${stray} goes with --target, the agent image target to roll back`,
        rollbackUsage,
      )
    return undefined
  }
  if (values.to !== undefined)
    throw badFlag(
      '--to names a release on the signed road; with --target, name a kept image with --digest',
      keptRollbackUsage,
    )
  return {
    target,
    environment,
    digest: text(values.digest),
    account: text(values.account),
    region: text(values.region),
    application: text(values.application),
    credentials: text(values.credentials),
    signKey: text(values['sign-key']),
  }
}

/** Parses baori rollback's flags; the environment is production unless named. */
export function rollbackFlagsOf(args: readonly string[]): RollbackFlags {
  const values = strictly(args, options, rollbackUsage)
  const environment = text(values.env) ?? 'production'
  if (!/^[a-z0-9][a-z0-9-]{0,63}$/u.test(environment))
    throw badFlag(
      `--env takes a lowercase name of letters, digits and hyphens, not ${environment}`,
      rollbackUsage,
    )
  const kept = keptOf(values, environment)
  if (kept !== undefined) return { environment, kept }
  const to = text(values.to)
  if (to !== undefined && !/^sha256:[0-9a-f]{64}$/u.test(to))
    throw badFlag('--to takes a release digest, sha256: and 64 letters and digits', rollbackUsage)
  return { environment, ...(to === undefined ? {} : { to }) }
}
