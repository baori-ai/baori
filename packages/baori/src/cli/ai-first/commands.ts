/** The commands of the AI-first flow (Phase I): create, leave, band, preview, receipt, erase, risk and trust-card. */
import {
  northstarFlagsOf,
  riskCommand,
  trustCardCommand,
} from '../../northstar/northstar-command.js'
import { bandCommand } from '../band/band-command.js'
import { terminalConfirm } from '../connections/confirm.js'
import { createCommand, createFlagsOf, createSeams } from '../create/create-command.js'
import { readEnvironment } from '../../config.js'
import { eraseEntry } from '../erase/erase-entry.js'
import { leaveCommand, leaveFlagsOf, leaveSeams } from '../leave/leave-command.js'
import type { CliSeams, Handler } from '../main.js'
import { previewCommand } from '../preview/preview-command.js'
import { receiptCommand } from '../receipt/receipt-command.js'
import { receiptFlagsOf, receiptSeamsOf } from '../receipt/receipt-seams.js'

/** The settings the risk sentence and the trust card read their flags from: a test's, else the process's. */
const northstarSeams = (seams: CliSeams): { env: (name: string) => string | undefined } => ({
  env: seams.env ?? readEnvironment,
})

const commands: readonly (readonly [string, Handler])[] = [
  ['erase', eraseEntry],
  ['band', (_rest, io) => bandCommand(io)],
  ['create', (rest, io) => createCommand(createFlagsOf(rest), io, createSeams())],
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
