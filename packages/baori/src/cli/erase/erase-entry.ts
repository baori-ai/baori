/**
 * baori erase: erase case <id> or erase subject <kind> <id>, each with the confirm prompt of the terminal and the
 * road to the connected server (the release signer, clock and fetch of the CLI).
 */
import { parseArgs } from 'node:util'

import type { Io } from '../io.js'
import { terminalConfirm } from '../connections/confirm.js'
import type { CliSeams } from '../main.js'
import { released } from '../release/release-seams.js'
import { eraseCommand, eraseFlagsOf, type EraseSeams } from './erase-command.js'
import { eraseSubjectCommand, subjectEraseFlagsOf } from './erase-subject.js'

/** The erase seams of the CLI: the terminal's prompt and the road through the release signer. */
function eraseSeamsOf(seams: CliSeams, io: Io): EraseSeams {
  const { release } = released(seams, io)
  return {
    confirm: (seams.terminal ?? terminalConfirm)(),
    remote: { signer: release.signer, clock: release.clock, fetch: seams.fetch ?? fetch },
  }
}

/** baori erase, for a case or a subject. */
export function eraseEntry(rest: readonly string[], io: Io, seams: CliSeams): Promise<number> {
  const options = { env: { type: 'string' } } as const
  const [what] = parseArgs({
    args: [...rest],
    options,
    allowPositionals: true,
    strict: false,
  }).positionals
  if (what === 'subject') {
    const flags = subjectEraseFlagsOf(rest)
    return eraseSubjectCommand(flags, io, eraseSeamsOf(seams, io))
  }
  const flags = eraseFlagsOf(rest)
  return eraseCommand(flags, io, eraseSeamsOf(seams, io))
}
