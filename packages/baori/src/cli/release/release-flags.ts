import { parseArgs, type ParseArgsConfig } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import type { ReleaseTarget } from '../../release/content.js'
import type { SignerScope } from '../../seams/signer.js'

/** The flags of baori release: the target and the signer scope. */
export interface ReleaseFlags {
  readonly target: ReleaseTarget
  readonly sign: SignerScope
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
}

/** How baori release is run. */
export const releaseUsage = 'baori release [--image] [--sign test|strict]'

/** Parses baori release's flags: the source target and the test signer unless named. */
export function releaseFlagsOf(args: readonly string[]): ReleaseFlags {
  const values = strictly(args, releaseOptions, releaseUsage)
  const sign = text(values.sign) ?? 'test'
  if (sign !== 'test' && sign !== 'strict')
    throw badFlag(`--sign takes test or strict, and ${sign} is neither`, releaseUsage)
  return { target: values.image === true ? 'image' : 'source', sign }
}
