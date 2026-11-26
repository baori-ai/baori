/**
 * The real wiring of the Egret chain on the laptop: the release seams (the local gate, the signer choice, the
 * scrub scanner, the clock and .baori/ship), the scrub hook's writer and baori test with its cases run through the
 * guard on fakes (test/guard-runners.ts).
 */
import { localGateOf } from '../../case-test/local-gate.js'
import type { ReleaseSeams } from '../../seams/release.js'
import { scanText } from '../../scrub/index.js'
import { policyStrictKey, signerChoice, thisLaptop } from '../../signer/index.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { guardRunners } from '../test/guard-runners.js'
import { testCommand, testFlagsOf } from '../test/test-command.js'

/** The release seams of this laptop. The gate's project checks are the build that runs right after it. */
function laptopReleaseSeams(): ReleaseSeams {
  const clock = (): Date => new Date()
  return {
    gate: localGateOf({ checks: () => Promise.resolve({ passed: 0, failed: 0 }), clock }),
    signer: signerChoice({ strictKey: (project) => policyStrictKey(thisLaptop())(project) }),
    scanner: scanText,
    clock,
    writeDir: '.baori/ship',
  }
}

/** The command seams with this laptop's release seams wherever a test gave none. */
export function released(seams: CliSeams): CliSeams & { release: ReleaseSeams } {
  return { ...seams, release: seams.release ?? laptopReleaseSeams() }
}

/** The hook prints whole lines; each reaches the person through the command's own writer. */
export function writerOf(io: Io): { write: (text: string | Uint8Array) => boolean } {
  return {
    write: (text) => {
      io.out(String(text).replace(/\n$/u, ''))
      return true
    },
  }
}

/** baori test, its cases run through the guard on fakes unless a test gives its own runners. */
export async function testThroughGuard(
  rest: readonly string[],
  io: Io,
  seams: CliSeams,
): Promise<number> {
  if (seams.cases !== undefined) return testCommand(testFlagsOf(rest), io, seams)
  const runners = guardRunners({ root: io.cwd, buildGuard: seams.buildGuard, say: io.err })
  try {
    const cases = { runCase: runners.runCase, runAttack: runners.runAttack }
    return await testCommand(testFlagsOf(rest), io, { ...seams, cases })
  } finally {
    await runners.stop()
  }
}
