/**
 * The release seams: what baori release needs from the rest of the laptop, so each part is swapped for a fake in a
 * test. The LocalGate runs the checks, the frozen case tests and the attack fixtures before anything is built.
 */
import type { EvalVerdict } from '../case-test/evals/score.js'
import type { Scanner } from './scrub.js'
import type { SignerChoice } from './signer.js'

/** How many of one kind of gate run passed and failed. */
export interface GateCount {
  readonly passed: number
  readonly failed: number
}

/** What the local gate found: the project checks, the frozen case tests and the attack fixtures. */
export interface GateResult {
  readonly checks: GateCount
  readonly case_tests: GateCount
  readonly attack_fixtures: GateCount
  /** What each agent scores on its eval cases, when the gate judges them. */
  readonly evals?: readonly EvalVerdict[]
}

/** Runs the local gate over the project folder. */
export type LocalGate = (root: string) => Promise<GateResult>

/** The parts baori release runs through: gate, signer, scanner, clock and the folder it writes releases into. */
export interface ReleaseSeams {
  readonly gate: LocalGate
  readonly signer: SignerChoice
  readonly scanner: Scanner
  readonly clock: () => Date
  readonly writeDir: string
}
