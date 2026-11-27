import { runLines } from '../../logs/format.js'
import { readRunLog } from '../../logs/read.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { released } from '../release/release-seams.js'
import { logsFlagsOf } from './logs-flags.js'

/**
 * baori logs --env <name> [--run <id>] [--limit n] [--since <cursor>]: reads the run log of the connected server for
 * the last 7 days. A refusal prints the server's own sentence through the usual error path.
 */
export async function logsCommand(
  rest: readonly string[],
  io: Io,
  seams: CliSeams,
): Promise<number> {
  const flags = logsFlagsOf(rest)
  const { release } = released(seams, io)
  const page = await readRunLog({
    root: io.cwd,
    ...flags,
    signer: release.signer,
    clock: release.clock,
    ...(seams.fetch === undefined ? {} : { fetch: seams.fetch }),
    ...(seams.road === undefined ? {} : { road: seams.road }),
    say: io.out,
  })
  for (const line of runLines(page.runs)) io.out(line)
  if (page.nextCursor !== undefined)
    io.out(`More runs: baori logs --env ${flags.environment} --since ${page.nextCursor}`)
  return 0
}
