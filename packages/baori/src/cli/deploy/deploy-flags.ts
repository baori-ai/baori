import type { PolicyLimits } from '@baori/signer'

import { strictly, text } from '../release/release-flags.js'
import { scalingOf, scalingOptions, type EstimateScaling } from './estimate-scaling.js'

/** The flags of baori deploy. There is no default key and no default target. */
export interface DeployFlags extends EstimateScaling {
  readonly target?: string
  readonly environment: string
  readonly company?: string
  /** One application of a company that has more, so two of them share no environment. */
  readonly application?: string
  /** Takes, once, an environment made before environments had an owner. */
  readonly claimEnvironment?: boolean
  readonly credentials?: string
  readonly account?: string
  readonly region?: string
  readonly state?: string
  /** The runtime's own address the first trust policy is sent to. */
  readonly to?: string
  /** The public key file of the person's presence key, for the first trust policy. */
  readonly presenceKey?: string
  /** The cosign private key file that signs the agent image, for --target aws only. */
  readonly signKey?: string
  /** The plan limits the first trust policy carries, set only by the library. */
  readonly limits?: PolicyLimits
  readonly estimate: boolean
  /** Takes the environment away and keeps its data, in place of a deploy. */
  readonly remove?: boolean
  /** Says which agent images are still needed, in place of a deploy. */
  readonly images?: boolean
}

const deployOptions = {
  target: { type: 'string' },
  environment: { type: 'string' },
  company: { type: 'string' },
  application: { type: 'string' },
  'claim-environment': { type: 'boolean' },
  credentials: { type: 'string' },
  account: { type: 'string' },
  region: { type: 'string' },
  state: { type: 'string' },
  to: { type: 'string' },
  'presence-key': { type: 'string' },
  'sign-key': { type: 'string' },
  estimate: { type: 'boolean' },
  remove: { type: 'boolean' },
  images: { type: 'boolean' },
  ...scalingOptions,
} as const

/** The usage line of baori deploy, said in every flag refusal. */
export const deployUsage =
  'baori deploy --target server|aws|azure|gcp|digitalocean --to https://<your runtime address> --presence-key <public key file> [--credentials env|env:<PREFIX> --account <id> --region <name> --sign-key <cosign private key>] [--application <name> | --claim-environment] [--estimate [--lanes <n>] [--reserved <n>] [--memory-mb <n>] | --remove | --images]'

const named = [
  'target',
  'company',
  'application',
  'credentials',
  'account',
  'region',
  'state',
  'to',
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
  const presence = text(values['presence-key'])
  const signKey = text(values['sign-key'])
  return {
    ...strings,
    ...(signKey === undefined ? {} : { signKey }),
    ...(presence === undefined ? {} : { presenceKey: presence }),
    ...(values['claim-environment'] === true ? { claimEnvironment: true } : {}),
    environment: text(values.environment) ?? 'production',
    ...scalingOf(values),
    estimate: values.estimate === true,
    ...(values.remove === true ? { remove: true } : {}),
    ...(values.images === true ? { images: true } : {}),
  }
}
