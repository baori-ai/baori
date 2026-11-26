/**
 * The real wiring of the Egret chain on the laptop: the release seams (the local gate, the signer choice, the
 * scrub scanner, the clock and .baori/ship), the scrub hook's writer and baori test with its cases run through the
 * guard on fakes (test/guard-runners.ts). The release gate runs the same guard runners as baori test, so a case and
 * every attack fixture count as passed only when the agent ran on them.
 */
import { localGateOf } from '../../case-test/local-gate.js'
import type { LocalGate, ReleaseSeams } from '../../seams/release.js'
import { scanText } from '../../scrub/index.js'
import { policyStrictKey, signerChoice, thisLaptop } from '../../signer/index.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { guardRunners } from '../test/guard-runners.js'
import { testCommand, testFlagsOf } from '../test/test-command.js'

/** The gate of this laptop: the project build as its checks, then each frozen case and attack through the guard. */
function laptopGate(seams: CliSeams, io: Io, clock: () => Date): LocalGate {
  return async (root) => {
    const runners = guardRunners({ root, buildGuard: seams.buildGuard, say: io.err })
    try {
      const { runCase, runAttack, checks } = runners
      return await localGateOf({ checks, clock, runCase, runAttack })(root)
    } finally {
      await runners.stop()
    }
  }
}

/** The release seams of this laptop. */
function laptopReleaseSeams(seams: CliSeams, io: Io): ReleaseSeams {
  const clock = (): Date => new Date()
  return {
    gate: laptopGate(seams, io, clock),
    signer: signerChoice({ strictKey: (project) => policyStrictKey(thisLaptop())(project) }),
    scanner: scanText,
    clock,
    writeDir: '.baori/ship',
  }
}

/** The command seams with this laptop's release seams wherever a test gave none. */
export function released(seams: CliSeams, io: Io): CliSeams & { release: ReleaseSeams } {
  return { ...seams, release: seams.release ?? laptopReleaseSeams(seams, io) }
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
export function testThroughGuard(
  rest: readonly string[],
  io: Io,
  seams: CliSeams,
): Promise<number> {
  return testCommand(testFlagsOf(rest), io, seams)
}
