/** baori sandbox:check, the session-start check (A-04, A-09, issue 195). */
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  appsWithOwnSettings,
  holdsSettings,
  nearestApp,
  settingsFolder,
  topOf,
} from '../../sandbox/app-home.js'
import { sandboxGate } from '../../sandbox/gate.js'
import {
  CASES_DENY,
  CASES_SANDBOX_DENY,
  HOST_FILES,
  withCasesDeny,
} from '../../sandbox/host-settings.js'
import { sandboxSettingsWriter } from '../../sandbox/writer.js'
import type { SandboxSettingsWriter } from '../../seams/ai-first.js'
import type { Io } from '../io.js'

/**
 * Merges the saved-case deny into the committed Claude Code settings, keeping every other entry (A-09, AC-111). Gives
 * 1 when it cannot. The writer is a seam so a test can refuse the write the same way for every user, root included.
 */
export function mergeCasesDeny(
  root: string,
  io: Io,
  write: (file: string, text: string) => void = writeFileSync,
): number {
  const file = join(root, HOST_FILES['claude-code'])
  if (!existsSync(file)) return 0
  const entries = [...CASES_DENY, `${CASES_SANDBOX_DENY} (sandbox.filesystem.denyRead)`].join(', ')
  const stuck = (why: string): number => {
    io.err(
      `Baori could not add the saved-case deny to ${HOST_FILES['claude-code']} because ${why}. Add these entries yourself: ${entries}.`,
    )
    return 1
  }
  let text: string
  try {
    text = readFileSync(file, 'utf8')
  } catch {
    return stuck('it cannot be read')
  }
  const merged = withCasesDeny(text)
  if (merged === undefined) return stuck('it is not a JSON object')
  if (merged === text) return 0
  try {
    write(file, merged)
  } catch {
    return stuck('it cannot be written')
  }
  io.out(`Added the saved-case deny to ${HOST_FILES['claude-code']}; no other entry changed.`)
  return 0
}

/** Where the app is and which folder to open for it, for a session that was opened elsewhere. */
const openSentence = (app: string, folder: string): string =>
  `The Baori app of this repository is in ${app}. To work on the agent, open ${folder}; your other work here goes on as usual.`

/** What a session in a folder is for one app: the right folder, a wrong one, or one whose settings are gone. */
function standingOf(folder: string, app: string): 'right' | 'gone' | 'elsewhere' {
  const settings = settingsFolder(app)
  if (settings !== undefined) return settings === folder ? 'right' : 'elsewhere'
  const top = topOf(app)
  return folder === app || (folder === top && !holdsSettings(top)) ? 'gone' : 'elsewhere'
}

/**
 * In the folder that holds Baori's settings it merges the saved-case deny into them and runs the gate baori create
 * runs, which refuses the session when they are missing or weakened. In any other folder of a repository with a Baori
 * app it says which folder to open and the session goes on; the team's own settings there are never touched. With no
 * Baori app it does nothing.
 */
export async function sandboxCheckCommand(
  io: Io,
  writer: SandboxSettingsWriter = sandboxSettingsWriter(),
): Promise<number> {
  const near = nearestApp(io.cwd)
  const standing = near === undefined ? 'elsewhere' : standingOf(io.cwd, near)
  if (standing === 'right') {
    const merged = mergeCasesDeny(io.cwd, io)
    return merged === 0 ? sandboxGate(io.cwd, writer, io) : merged
  }
  if (standing === 'gone') return sandboxGate(io.cwd, writer, io)
  const others = appsWithOwnSettings(io.cwd).filter((app) => app !== near)
  for (const app of near === undefined ? others : [near, ...others])
    io.out(openSentence(app, settingsFolder(app) ?? app))
  return 0
}
