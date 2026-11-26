import { badFlag } from '../../errors/cli.js'
import { buildGuard } from '../guard-process.js'
import type { Io } from '../io.js'
import { caseMode, freezeMode, type CaseSeams } from './case-mode.js'
import { guardRunners } from './guard-runners.js'
import { scaleMode, type ScaleSeams } from './scale-mode.js'
import { testFlagsOf, type TestFlags } from './test-flags.js'

export { scaleFolder } from './scale-mode.js'
export { testFlagsOf, type TestFlags }

/** The boundaries a test replaces: how the guard is built, how guard scale runs, and the case test's parts. */
export interface TestSeams extends ScaleSeams {
  readonly cases?: CaseSeams
}

/**
 * baori test: with no flag, runs every frozen case test and its attack fixtures and records the case fingerprint and
 * the attack library in its report. --made-up forces the made-up copy, --json prints the report as JSON, --freeze
 * <case-id> freezes a case, and --scale runs guard scale as before. Cases and attack fixtures run through the guard
 * on fakes unless a test gives its own runners. Exits non-zero when any test fails.
 */
export async function testCommand(
  flags: TestFlags,
  io: Io,
  seams: TestSeams = { buildGuard },
): Promise<number> {
  const modes = [flags.scale, flags.freeze !== undefined].filter(Boolean).length
  if (modes > 1)
    throw badFlag('baori test takes --scale or --freeze, not both', 'baori test --scale')
  if (flags.scale) return scaleMode(io, seams)
  if (flags.freeze !== undefined) return freezeMode(flags.freeze, io, seams.cases ?? {})
  if (seams.cases !== undefined) return caseMode(flags, io, seams.cases)
  const runners = guardRunners({ root: io.cwd, buildGuard: seams.buildGuard, say: io.err })
  try {
    return await caseMode(flags, io, { runCase: runners.runCase, runAttack: runners.runAttack })
  } finally {
    await runners.stop()
  }
}
