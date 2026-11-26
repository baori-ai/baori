import { badFlag } from '../../errors/cli.js'
import { strictly, text } from '../release/release-flags.js'

/** The flags of baori rollback: the environment and, optionally, the release to go back to. */
export interface RollbackFlags {
  readonly environment: string
  readonly to?: string
}

const rollbackUsage = 'baori rollback [--env <name>] [--to <release digest>]'

/** Parses baori rollback's flags; the environment is production unless named. */
export function rollbackFlagsOf(args: readonly string[]): RollbackFlags {
  const values = strictly(args, { env: { type: 'string' }, to: { type: 'string' } }, rollbackUsage)
  const environment = text(values.env) ?? 'production'
  if (!/^[a-z0-9][a-z0-9-]{0,63}$/u.test(environment))
    throw badFlag(
      `--env takes a lowercase name of letters, digits and hyphens, not ${environment}`,
      rollbackUsage,
    )
  const to = text(values.to)
  if (to !== undefined && !/^sha256:[0-9a-f]{64}$/u.test(to))
    throw badFlag('--to takes a release digest, sha256: and 64 letters and digits', rollbackUsage)
  return { environment, ...(to === undefined ? {} : { to }) }
}
