/** The commands of the AI-first flow (Phase I): create, leave, band, preview, receipt, erase, risk and trust-card. */
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  northstarFlagsOf,
  riskCommand,
  trustCardCommand,
} from '../../northstar/northstar-command.js'
import { bandCommand } from '../band/band-command.js'
import { terminalConfirm } from '../connections/confirm.js'
import { createCommand, createFlagsOf, createSeams } from '../create/create-command.js'
import { readEnvironment } from '../../config.js'
import { gitTopOf } from '../../create/checker-files.js'
import { sandboxGate } from '../../sandbox/gate.js'
import {
  CASES_DENY,
  CASES_SANDBOX_DENY,
  HOST_FILES,
  withCasesDeny,
} from '../../sandbox/host-settings.js'
import { sandboxSettingsWriter } from '../../sandbox/writer.js'
import { eraseEntry } from '../erase/erase-entry.js'
import { leaveCommand, leaveFlagsOf, leaveSeams } from '../leave/leave-command.js'
import type { CliSeams, Handler } from '../main.js'
import { previewCommand } from '../preview/preview-command.js'
import { receiptCommand } from '../receipt/receipt-command.js'
import { receiptFlagsOf, receiptSeamsOf } from '../receipt/receipt-seams.js'
import type { Io } from '../io.js'

const isBaoriFolder = (folder: string): boolean =>
  existsSync(join(folder, 'baori.config.ts')) ||
  existsSync(join(folder, 'agents', 'baori.config.ts'))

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

/**
 * baori sandbox:check, the session-start check (A-04, A-09): in a Baori project it merges the saved-case deny into
 * the settings, then runs the same sandbox gate baori create runs. Outside a Baori project it does nothing.
 */
export async function sandboxCheckCommand(io: Io): Promise<number> {
  const root = gitTopOf(io.cwd) ?? io.cwd
  if (!isBaoriFolder(io.cwd) && !isBaoriFolder(root)) return 0
  const merged = mergeCasesDeny(root, io)
  return merged === 0 ? sandboxGate(root, sandboxSettingsWriter(), io) : merged
}

/** The settings the risk sentence and the trust card read their flags from: a test's, else the process's. */
const northstarSeams = (seams: CliSeams): { env: (name: string) => string | undefined } => ({
  env: seams.env ?? readEnvironment,
})

const commands: readonly (readonly [string, Handler])[] = [
  ['erase', eraseEntry],
  ['band', (_rest, io) => bandCommand(io)],
  ['sandbox:check', (_rest, io) => sandboxCheckCommand(io)],
  [
    'create',
    (rest, io, seams) => createCommand(createFlagsOf(rest), io, seams.create ?? createSeams()),
  ],
  [
    'leave',
    (rest, io, seams) =>
      leaveCommand(leaveFlagsOf(rest), io, leaveSeams((seams.terminal ?? terminalConfirm)())),
  ],
  ['preview', (_rest, io) => previewCommand(io)],
  ['receipt', (rest, io) => receiptCommand(receiptFlagsOf(rest), io, receiptSeamsOf(io.cwd))],
  ['risk', (rest, io, seams) => riskCommand(northstarFlagsOf(rest), io, northstarSeams(seams))],
  [
    'trust-card',
    (rest, io, seams) => trustCardCommand(northstarFlagsOf(rest), io, northstarSeams(seams)),
  ],
]

/** The AI-first commands by name, for the command table of main. */
export const aiFirstCommands = (): readonly (readonly [string, Handler])[] => commands
