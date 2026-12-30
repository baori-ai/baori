import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'

const usage = 'baori test --evals [--agent <name>] [--live [--yes]]'

/** What baori test --evals was told. */
export interface EvalFlags {
  readonly live: boolean
  readonly yes: boolean
  readonly agent?: string
}

/** Reads the flags of baori test --evals: --agent, --live and --yes. */
export function evalFlagsOf(args: readonly string[]): EvalFlags {
  const parse = () => {
    try {
      const options = {
        evals: { type: 'boolean' },
        agent: { type: 'string' },
        live: { type: 'boolean', default: false },
        yes: { type: 'boolean', default: false },
      } as const
      return parseArgs({ args: [...args], options, allowPositionals: false }).values
    } catch {
      throw badFlag('baori test --evals takes --agent, --live and --yes only', usage)
    }
  }
  const { live, yes, agent } = parse()
  if (yes && !live) throw badFlag('--yes agrees to spend, so it needs --live', usage)
  return { live, yes, ...(agent === undefined ? {} : { agent }) }
}
