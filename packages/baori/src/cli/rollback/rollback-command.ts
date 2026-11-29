import { runRollback } from '../../rollback/index.js'
import { rollbackKept } from '../deploy/release/rollback-kept.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { released } from '../release/release-seams.js'
import { rollbackFlagsOf } from './rollback-flags.js'

/**
 * baori rollback [--env <name>] [--to <release digest>]: asks the connected server to run the previous approved
 * release again, with one presence prompt. The work lives in src/rollback. With --target aws|azure|gcp|digitalocean
 * it redeploys a kept, signed agent image instead, with no build, push or sign (AF-D122, AF-D164).
 */
export async function rollbackCommand(
  rest: readonly string[],
  io: Io,
  seams: CliSeams,
): Promise<number> {
  const flags = rollbackFlagsOf(rest)
  if (flags.kept !== undefined) return rollbackKept(flags.kept, io, seams)
  const { release } = released(seams, io)
  await runRollback({
    root: io.cwd,
    environment: flags.environment,
    ...(flags.to === undefined ? {} : { to: flags.to }),
    signer: release.signer,
    clock: release.clock,
    ...(seams.fetch === undefined ? {} : { fetch: seams.fetch }),
    ...(seams.road === undefined ? {} : { road: seams.road }),
    say: io.out,
  })
  return 0
}
