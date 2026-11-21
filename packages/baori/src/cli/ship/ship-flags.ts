import { parseArgs, type ParseArgsConfig } from 'node:util'

import { badFlag } from '../../errors/cli.js'

/** The flags of baori ship. */
export interface ShipFlags {
  readonly dryRun: boolean
  readonly signKey?: string
  readonly repository?: string
  readonly imageTag?: string
  readonly environment: string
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

const shipOptions: Options = {
  'dry-run': { type: 'boolean' },
  'sign-key': { type: 'string' },
  repository: { type: 'string' },
  'image-tag': { type: 'string' },
  environment: { type: 'string' },
}

const shipUsage =
  'baori ship --sign-key <cosign key> [--repository <name>] [--environment <name>] [--dry-run]'

const text = (value: unknown): string | undefined => (typeof value === 'string' ? value : undefined)

/** Parses baori ship's flags; the environment is staging unless named, as a ship stops at staging. */
export function shipFlagsOf(args: readonly string[]): ShipFlags {
  const values = strictly(args, shipOptions, shipUsage)
  const signKey = text(values['sign-key'])
  const repository = text(values.repository)
  const imageTag = text(values['image-tag'])
  return {
    dryRun: values['dry-run'] === true,
    environment: text(values.environment) ?? 'staging',
    ...(signKey === undefined ? {} : { signKey }),
    ...(repository === undefined ? {} : { repository }),
    ...(imageTag === undefined ? {} : { imageTag }),
  }
}

export { text }
