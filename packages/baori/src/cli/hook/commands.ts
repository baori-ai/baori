/** The commands the hooks of the Baori plugin run: the scrub of each message and the app guard before each tool call. */
import { fileSessionMarks } from '../../case/session-marks.js'
import type { Handler } from '../main.js'
import { writerOf } from '../release/release-seams.js'
import { appGuardCommand } from './guard/app-guard-command.js'
import { runScrubHook } from './scrub-hook-entry.js'

const commands: readonly (readonly [string, Handler])[] = [
  [
    'hook:scrub',
    (_rest, io, seams) =>
      runScrubHook(seams.stdin ?? process.stdin, writerOf(io), {
        marks: seams.marks ?? fileSessionMarks(),
      }),
  ],
  ['hook:app-guard', (rest, io, seams) => appGuardCommand(rest, io, seams.stdin ?? process.stdin)],
]

/** The hook commands by name, for the command table of main. */
export const hookCommands = (): readonly (readonly [string, Handler])[] => commands
