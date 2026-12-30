import { parseArgs, type ParseArgsConfig } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import type { ReleaseTarget } from '../../release/content.js'
import type { SignerScope } from '../../seams/signer.js'

/** The flags of baori release: the target, the signer scope, the environment and whether it runs headless in CI. */
export interface ReleaseFlags {
  readonly target: ReleaseTarget
  readonly sign: SignerScope
  /** The environment the release goes to: staging for a test signature, production for a strict one. */
  readonly environment: string
  /** Set when --env names none: the environments file then says it, from the checked out branch or tag. */
  readonly fromRef?: true
  /** --ci: headless, never a prompt, keyless when the CI hands out a token, one JSON line on stdout. */
  readonly ci?: boolean
  /** --location: the location gate the release goes to, with the signed image baori deploy recorded. */
  readonly location?: string
}

type Options = NonNullable<ParseArgsConfig['options']>

/** Reads flags strictly: an unknown flag, a missing value or a stray word is refused with the usage. */
export function strictly(
  args: readonly string[],
  options: Options,
  usage: string,
): Record<string, string | boolean | (string | boolean)[] | undefined> {
  try {
    return parseArgs({ args: [...args], options, strict: true, allowPositionals: false }).values
  } catch (error) {
    throw badFlag((error as Error).message.replace(/\.$/u, ''), usage)
  }
}

/** A flag's value when it is text. */
export const text = (value: unknown): string | undefined =>
  typeof value === 'string' ? value : undefined

const releaseOptions: Options = {
  image: { type: 'boolean' },
  sign: { type: 'string' },
  env: { type: 'string' },
  ci: { type: 'boolean' },
  location: { type: 'string' },
}

/** How baori release is run. */
export const releaseUsage =
  'baori release [--image] [--sign test|strict] [--env <name>] [--location <name>] [--ci]'

const locationOf = (value: unknown): string | undefined => {
  const location = text(value)
  if (location === undefined || /^[a-z0-9][a-z0-9-]{0,63}$/u.test(location)) return location
  throw badFlag(
    `--location takes a lowercase name of letters, digits and hyphens, not ${location}`,
    releaseUsage,
  )
}

const environmentOf = (value: unknown, sign: SignerScope): string => {
  const environment = text(value) ?? (sign === 'strict' ? 'production' : 'staging')
  if (/^[a-z0-9][a-z0-9-]{0,63}$/u.test(environment)) return environment
  throw badFlag(
    `--env takes a lowercase name of letters, digits and hyphens, not ${environment}`,
    releaseUsage,
  )
}

/** Parses baori release's flags: the source target and the test signer unless named. */
export function releaseFlagsOf(args: readonly string[]): ReleaseFlags {
  const values = strictly(args, releaseOptions, releaseUsage)
  const sign = text(values.sign) ?? 'test'
  if (sign !== 'test' && sign !== 'strict')
    throw badFlag(`--sign takes test or strict, and ${sign} is neither`, releaseUsage)
  const environment = environmentOf(values.env, sign)
  const location = locationOf(values.location)
  return {
    target: values.image === true || location !== undefined ? 'image' : 'source',
    sign,
    environment,
    ...(values.env === undefined ? { fromRef: true as const } : {}),
    ...(values.ci === true ? { ci: true } : {}),
    ...(location === undefined ? {} : { location }),
  }
}
