/** The local gate (seam local-gate): the project checks, the frozen case tests and the attack fixtures, run before a release. */
import type { GateCount, GateResult, LocalGate } from '../seams/release.js'
import { loadAttacks, readSeenSerial, type AttackLoad } from './attacks.js'
import { runFrozenCases, type AttackRunner, type CaseRunner } from './run-case.js'
import { tallyOf } from './report.js'

/**
 * What the gate runs through: the project checks, the clock and the two runners. The runners are required: a case
 * or an attack fixture counts as passed only when the agent ran on it.
 */
export interface GateParts {
  readonly checks: (root: string) => Promise<GateCount>
  readonly clock: () => Date
  readonly runCase: CaseRunner
  readonly runAttack: AttackRunner
  readonly library?: AttackLoad['file']
  /** Judges the scores of the eval cases on the project the checks built. */
  readonly evals?: () => Promise<NonNullable<GateResult['evals']>>
}

/** Makes the LocalGate: runs the checks, then every frozen case test on the made-up copy with its attack fixtures. */
export function localGateOf(parts: GateParts): LocalGate {
  return async (root) => {
    const library = await loadAttacks({
      clock: parts.clock,
      seenSerial: await readSeenSerial(root),
      ...(parts.library === undefined ? {} : { file: parts.library }),
    })
    const report = await runFrozenCases({
      root,
      library,
      madeUpOnly: true,
      runCase: parts.runCase,
      runAttack: parts.runAttack,
    })
    const counts = { checks: await parts.checks(root), ...tallyOf(report) }
    return parts.evals === undefined ? counts : { ...counts, evals: await parts.evals() }
  }
}
