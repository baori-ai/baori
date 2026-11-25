import { strictly, text } from '../ship/ship-flags.js'

/** The flags of baori deploy. There is no default key and no default target. */
export interface DeployFlags {
  readonly target?: string
  readonly image?: string
  readonly payload?: string
  readonly signature?: string
  readonly key?: string
  readonly environment: string
  readonly company?: string
  readonly credentials?: string
  readonly account?: string
  readonly region?: string
  readonly state?: string
  readonly rollback: boolean
  readonly estimate: boolean
}

const deployOptions = {
  target: { type: 'string' },
  image: { type: 'string' },
  payload: { type: 'string' },
  signature: { type: 'string' },
  key: { type: 'string' },
  environment: { type: 'string' },
  company: { type: 'string' },
  credentials: { type: 'string' },
  account: { type: 'string' },
  region: { type: 'string' },
  state: { type: 'string' },
  rollback: { type: 'boolean' },
  estimate: { type: 'boolean' },
} as const

const deployUsage =
  'baori deploy --target server|aws --image <repository@sha256:...> --payload <file> --signature <bundle> --key <public key> [--credentials env|env:<PREFIX> --account <id> --region <name>] [--rollback | --estimate]'

const named = [
  'target',
  'image',
  'payload',
  'signature',
  'key',
  'company',
  'credentials',
  'account',
  'region',
  'state',
] as const

/** Parses baori deploy's flags; the environment is production unless named. */
export function deployFlagsOf(args: readonly string[]): DeployFlags {
  const values = strictly(args, deployOptions, deployUsage)
  const strings = Object.fromEntries(
    named.flatMap((name) => {
      const value = text(values[name])
      return value === undefined ? [] : [[name, value]]
    }),
  ) as Partial<Record<(typeof named)[number], string>>
  return {
    ...strings,
    environment: text(values.environment) ?? 'production',
    rollback: values.rollback === true,
    estimate: values.estimate === true,
  }
}
