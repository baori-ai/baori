import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { text } from '../release/release-flags.js'

/** The flags of baori pull: the environment and the release digest. */
export interface PullFlags {
  readonly environment: string
  readonly releaseDigest: string
}

/** The usage of baori pull, for its refusals and its help. */
export const pullUsage = 'baori pull [--env <name>] <release digest>'

/** Parses baori pull's flags; the environment is production unless named, the digest is required. */
export function pullFlagsOf(args: readonly string[]): PullFlags {
  let parsed
  try {
    parsed = parseArgs({
      args: [...args],
      options: { env: { type: 'string' } },
      strict: true,
      allowPositionals: true,
    })
  } catch (error) {
    throw badFlag((error as Error).message.replace(/\.$/u, ''), pullUsage)
  }
  const environment = text(parsed.values.env) ?? 'production'
  if (!/^[a-z0-9][a-z0-9-]{0,63}$/u.test(environment))
    throw badFlag(
      `--env takes a lowercase name of letters, digits and hyphens, not ${environment}`,
      pullUsage,
    )
  const [releaseDigest, ...extra] = parsed.positionals
  if (
    releaseDigest === undefined ||
    extra.length > 0 ||
    !/^sha256:[0-9a-f]{64}$/u.test(releaseDigest)
  )
    throw badFlag('Name one release digest, sha256: and 64 letters and digits', pullUsage)
  return { environment, releaseDigest }
}
