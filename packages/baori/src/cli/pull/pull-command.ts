import { runPull } from '../../pull/index.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { released } from '../release/release-seams.js'
import { pullFlagsOf } from './pull-flags.js'

/**
 * baori pull [--env <name>] <release digest>: asks the connected server to pull one approved release, with one
 * presence prompt. The work lives in src/pull.
 */
export async function pullCommand(
  rest: readonly string[],
  io: Io,
  seams: CliSeams,
): Promise<number> {
  const flags = pullFlagsOf(rest)
  const { release } = released(seams, io)
  await runPull({
    root: io.cwd,
    environment: flags.environment,
    releaseDigest: flags.releaseDigest,
    signer: release.signer,
    clock: release.clock,
    ...(seams.fetch === undefined ? {} : { fetch: seams.fetch }),
    ...(seams.road === undefined ? {} : { road: seams.road }),
    say: io.out,
  })
  return 0
}
