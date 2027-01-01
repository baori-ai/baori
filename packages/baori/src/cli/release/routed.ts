import { currentEnvironment } from '../../environments/current.js'
import { headless } from '../../release/ci/ci-signers.js'
import type { Io } from '../io.js'
import type { ReleaseCommandSeams } from './release-command.js'
import type { ReleaseFlags } from './release-flags.js'

/**
 * The flags with the environment the checked out branch or tag leads to, when they name none and an environments
 * file routes it. What CI may never do is refused first, before any ref is read.
 */
export async function routed(
  asked: ReleaseFlags,
  io: Io,
  seams: ReleaseCommandSeams,
): Promise<ReleaseFlags> {
  headless(asked, seams)
  const { fromRef, ...flags } = asked
  const current = fromRef === true ? await currentEnvironment(io.cwd) : undefined
  if (current === undefined) return flags
  io.out(`This release goes to ${current.name}, from the ${current.kind} ${current.ref}.`)
  return { ...flags, environment: current.name }
}
