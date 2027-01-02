import { badFlag } from '../../errors/cli.js'
import { maxRunLogLimit } from '../../logs/read.js'
import { strictly, text } from '../release/release-flags.js'

/** The flags of baori logs. */
export interface LogsFlags {
  readonly environment: string
  readonly limit: number
  readonly runId?: string
  readonly since?: string
}

/** The usage of baori logs, for its refusals and its help. */
export const usage = 'baori logs --env <name> [--run <id>] [--limit <1-50>] [--since <cursor>]'

const shape = (given: string | undefined, pattern: RegExp, what: string): string | undefined => {
  if (given !== undefined && !pattern.test(given)) throw badFlag(what, usage)
  return given
}

/** The limit a person gave, or the default of 20. */
function limitOf(given: string | undefined): number {
  if (given === undefined) return 20
  const limit = /^[0-9]+$/u.test(given) ? Number(given) : 0
  if (limit < 1 || limit > maxRunLogLimit)
    throw badFlag(`--limit takes a whole number from 1 to ${String(maxRunLogLimit)}`, usage)
  return limit
}

/** Parses baori logs' flags; --env is required. */
export function logsFlagsOf(args: readonly string[]): LogsFlags {
  const values = strictly(
    args,
    {
      env: { type: 'string' },
      run: { type: 'string' },
      limit: { type: 'string' },
      since: { type: 'string' },
    },
    usage,
  )
  const environment = shape(
    text(values.env) ?? '',
    /^[a-z0-9][a-z0-9-]{0,63}$/u,
    '--env takes a lowercase environment name',
  )
  const run = shape(
    text(values.run),
    /^[A-Za-z0-9_-]{1,64}$/u,
    '--run takes a run id of letters, digits, - and _',
  )
  const since = shape(
    text(values.since),
    /^[A-Za-z0-9_-]{1,128}$/u,
    '--since takes the cursor a previous page gave',
  )
  return {
    environment: environment ?? '',
    limit: limitOf(text(values.limit)),
    ...(run === undefined ? {} : { runId: run }),
    ...(since === undefined ? {} : { since }),
  }
}
