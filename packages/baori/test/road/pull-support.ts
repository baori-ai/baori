import type { Io } from '../../src/cli/io.js'
import type { CliSeams } from '../../src/cli/main.js'
import { writeServerRecord } from '../../src/road/record.js'
import type { Signer, SignerChoice, SignerScope } from '../../src/seams/signer.js'
import { keep } from '../cli-support.js'
import { commandSeams, scratchProject } from '../release/release-projects.js'
import { fixedClock, testKey } from '../release/release-support.js'
import { fakeNetwork, origin, policyDigest, type Logged, type Reply } from './road-support.js'

/** What a run leaves for the test to look at. */
export interface Ran {
  readonly done: Promise<number>
  readonly io: { readonly lines: string[] }
  readonly network: { readonly log: Logged[] }
  readonly scopes: SignerScope[]
  readonly drop: () => void
}

/** The fake presence helper: one prompt, signs with the scratch key or cancels. */
function presenceHelper(key: Signer, scopes: SignerScope[], cancel: boolean): SignerChoice {
  return (scope) => {
    scopes.push(scope)
    return Promise.resolve({
      keyid: key.keyid,
      scheme: key.scheme,
      presence: true,
      sign: (bytes: Uint8Array) => {
        if (cancel) return Promise.reject(new Error('cancelled'))
        return key.sign(bytes)
      },
    })
  }
}

/** Runs a presence-signing command against a fake server with a fake presence helper; the prompt signs or cancels. */
export async function runCommand(
  command: (rest: readonly string[], io: Io, seams: CliSeams) => Promise<number>,
  args: readonly string[],
  given: { readonly answer: (request: Logged) => Reply; readonly cancel?: boolean },
): Promise<Ran> {
  const { answer, cancel = false } = given
  const scratch = scratchProject(testKey('ec'))
  await writeServerRecord(scratch.root, {
    origin,
    policyDigest,
    recordedAt: '2026-11-26T09:00:00.000Z',
  })
  const io = keep(scratch.root)
  const network = fakeNetwork(answer)
  const scopes: SignerScope[] = []
  const base = commandSeams(scratch)
  const seams = {
    buildGuard: base.buildGuard,
    fetch: network.fetch,
    release: {
      ...base.release,
      clock: fixedClock,
      signer: presenceHelper(scratch.key.signer, scopes, cancel),
    },
  }
  const done = command(args, io, seams)
  return {
    done,
    io,
    network,
    scopes,
    drop: () => {
      scratch.drop()
    },
  }
}

export { origin, policyDigest }
