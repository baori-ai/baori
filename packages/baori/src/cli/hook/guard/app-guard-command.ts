/** baori hook:app-guard <host>, which the plugin runs before each file, search and shell call. */
import type { Readable } from 'node:stream'

import { readEnvironment } from '../../../config.js'
import type { Io } from '../../io.js'
import { writerOf } from '../../release/release-seams.js'
import { runAppGuard } from './app-guard-hook.js'

/**
 * Claude Code names the folder the session was opened in for its hooks alone; the folder beside the call follows each
 * "cd" of the session. Codex gives the folder of the session beside the call, and the variable of a Claude Code session
 * around it says nothing about it.
 */
export function appGuardCommand(
  [host]: readonly string[],
  io: Io,
  stdin: Readable,
): Promise<number> {
  const projectDir = host === 'claude-code' ? readEnvironment('CLAUDE_PROJECT_DIR') : undefined
  return runAppGuard(stdin, writerOf(io), { cwd: io.cwd, projectDir })
}
