/**
 * The real wiring of the Egret chain on the laptop: the release seams (the local gate, the signer choice, the
 * scrub scanner, the clock and .baori/ship), the scrub hook's writer and baori test with its cases run through the
 * guard on fakes (test/guard-runners.ts). The release gate runs the same guard runners as baori test, so a case and
 * every attack fixture count as passed only when the agent ran on them.
 */
import { policyStrictKey, signerChoice, thisLaptop, type Signer } from '@baori/signer'

import { judgeEvals } from '../../case-test/evals/gate-evals.js'
import { localGateOf } from '../../case-test/local-gate.js'
import type { LocalGate, ReleaseSeams } from '../../seams/release.js'
import { scanText } from '../../scrub/index.js'
import type { Io } from '../io.js'
import type { CliSeams } from '../main.js'
import { asBuildError } from '../key/signer-refusal.js'
import { evalFlagsOf } from '../test/eval-flags.js'
import { evalMode } from '../test/eval-mode.js'
import { guardRunners } from '../test/guard-runners.js'
import { testCommand, testFlagsOf } from '../test/test-command.js'

/** The public key a test key signer carries as PEM, hidden as it is there, so a release signed by it can be checked. */
function withPublicKey(signer: Signer, from: Signer): Signer {
  const { publicKeyPem } = from as Signer & { readonly publicKeyPem?: unknown }
  if (publicKeyPem === undefined) return signer
  return Object.defineProperty(signer, 'publicKeyPem', { value: publicKeyPem, enumerable: false })
}

/** The signers of @baori/signer, their refusals turned into BuildErrors on the way out. */
function refusingAsBuildError(
  choice: ReturnType<typeof signerChoice>,
): ReturnType<typeof signerChoice> {
  return async (scope, project) => {
    let signer: Signer
    try {
      signer = await choice(scope, project)
    } catch (error) {
      throw asBuildError(error)
    }
    const wrapped: Signer = {
      keyid: signer.keyid,
      scheme: signer.scheme,
      presence: signer.presence,
      sign: async (pae) => {
        try {
          return await signer.sign(pae)
        } catch (error) {
          throw asBuildError(error)
        }
      },
    }
    return withPublicKey(wrapped, signer)
  }
}

/** The gate of this laptop: the project build as its checks, then each frozen case and attack through the guard. */
function laptopGate(seams: CliSeams, io: Io, clock: () => Date): LocalGate {
  return async (root) => {
    const runners = guardRunners({ root, buildGuard: seams.buildGuard, say: io.err })
    try {
      const { runCase, runAttack, checks, built } = runners
      const evals = async () => {
        const verdicts = await judgeEvals(await built())
        for (const line of verdicts.flatMap(({ lines }) => lines)) io.err(line)
        return verdicts
      }
      return await localGateOf({ checks, clock, runCase, runAttack, evals })(root)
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
    signer: refusingAsBuildError(
      signerChoice({ strictKey: (project) => policyStrictKey(thisLaptop())(project) }),
    ),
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
  if (rest.includes('--evals')) return evalMode(evalFlagsOf(rest), io, seams)
  return testCommand(testFlagsOf(rest), io, seams)
}
