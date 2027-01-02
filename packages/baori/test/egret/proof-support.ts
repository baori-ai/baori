import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { caseAddCommand, type CaseAddSeams } from '../../src/cli/case/case-add-command.js'
import { fileSessionMarks, type SessionMarks } from '../../src/case/session-marks.js'
import { scanText } from '../../src/scrub/index.js'
import { emailScanner } from './case-support.js'

export const sessionId = '01a2b3c4-session-of-the-test'
export const minute = 60_000

/** A home folder of a test, with the folder its marks go to. No test writes in the real ~/.baori. */
export function marksHome(): { readonly folder: string; readonly marks: SessionMarks } {
  const folder = join(mkdtempSync(join(tmpdir(), 'baori-marks-')), '.baori', 'scrub-marks')
  return { folder, marks: fileSessionMarks(() => folder) }
}

export const bothOpen = { codex: true, claude: true }

/** The seams of a save whose session the hook read a message of, so many minutes ago. */
export function provenSeams(
  now: Date,
  { client = 'codex-mcp-client', minutes = 1 } = {},
): CaseAddSeams {
  const { marks } = marksHome()
  marks.renew(sessionId, new Date(now.getTime() - minutes * minute))
  return {
    scanner: emailScanner,
    clock: () => now,
    caller: { client, sessionId },
    marks,
    switches: bothOpen,
  }
}

/** Saves a real case as case_save does for a session of Codex with its switch open, and gives what went wrong. */
export async function saveProven(
  root: string,
  file: string,
  { marks, sessionId: id }: { readonly marks: SessionMarks; readonly sessionId: string },
): Promise<string[]> {
  const errors: string[] = []
  const io = { cwd: root, out: () => undefined, err: (line: string) => errors.push(line) }
  const caller = { client: 'codex-mcp-client', sessionId: id }
  const seams = { scanner: scanText, clock: () => new Date(), caller, marks, switches: bothOpen }
  const code = await caseAddCommand({ file }, io, seams)
  return code === 0 ? [] : [...errors, `exit ${String(code)}`]
}
