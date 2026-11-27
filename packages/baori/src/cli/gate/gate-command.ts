/**
 * baori gate: the local gate baori release runs (the project checks, the frozen case tests and the attack fixtures
 * through the guard), headless and on its own, so CI can run it before a release. Nothing is built, signed or sent.
 * Every other line goes to stderr; stdout holds exactly one JSON line, and the exit code is 0 on pass, 1 otherwise.
 */
import { BuildError } from '../../errors/BuildError.js'
import { checkGate } from '../../release/gate-receipt.js'
import type { ReleaseSeams } from '../../seams/release.js'
import type { Io } from '../io.js'
import type { GateFlags } from './gate-flags.js'

/** What baori gate runs through: the release seams, of which it uses the gate. */
export interface GateSeams {
  readonly release: Pick<ReleaseSeams, 'gate'>
}

const refusal = (error: unknown): { code: string; message: string } => ({
  code: error instanceof BuildError ? error.code : 'release-gate-failed',
  message: error instanceof Error ? error.message : String(error),
})

/** Runs the local gate and prints its one JSON line: ok, the code when it failed, and the counts. */
export async function gateCommand(_flags: GateFlags, io: Io, seams: GateSeams): Promise<number> {
  try {
    const checks = await seams.release.gate(io.cwd)
    try {
      checkGate(checks)
    } catch (error) {
      io.out(JSON.stringify({ ok: false, ...refusal(error), checks }))
      return 1
    }
    io.out(JSON.stringify({ ok: true, checks }))
    return 0
  } catch (error) {
    io.out(JSON.stringify({ ok: false, ...refusal(error) }))
    return 1
  }
}
