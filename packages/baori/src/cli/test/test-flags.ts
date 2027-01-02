import { badFlag } from '../../errors/cli.js'

/** The usage of baori test, for its refusals and its help. */
export const usage =
  'baori test [--scale | --freeze <case-id> | --made-up | --json | --evals [--agent <name>] [--live [--yes]]]'

/** What baori test was told. */
export interface TestFlags {
  readonly scale: boolean
  readonly madeUp: boolean
  readonly json: boolean
  readonly freeze?: string
}

/** Reads baori test's flags: --scale, --freeze <case-id>, --made-up and --json. */
export function testFlagsOf(args: readonly string[]): TestFlags {
  let freeze: string | undefined
  for (const [at, arg] of args.entries()) {
    if (args[at - 1] === '--freeze') continue
    if (arg === '--freeze') {
      freeze = args[at + 1]
      if (freeze === undefined) throw badFlag('baori test --freeze needs a case id', usage)
    } else if (!['--scale', '--made-up', '--json'].includes(arg)) {
      throw badFlag(`baori test has no ${arg}`, usage)
    }
  }
  const flags = {
    scale: args.includes('--scale'),
    madeUp: args.includes('--made-up'),
    json: args.includes('--json'),
  }
  return freeze === undefined ? flags : { ...flags, freeze }
}
