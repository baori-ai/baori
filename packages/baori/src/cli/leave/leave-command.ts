import { existsSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import type { CreateSeams, SetAsideReader } from '../../seams/ai-first.js'
import { gitCommitter } from '../../set-aside/git.js'
import { SET_ASIDE_FILE, setAsideReader } from '../../set-aside/reader.js'
import { ensureIgnored } from '../build/gitignore.js'
import type { Confirm } from '../connections/confirm.js'
import type { Io } from '../io.js'

/** The usage of baori leave, for its refusals and its help. */
export const usage = 'baori leave [--undo] [--yes] [--delete-cases]'

/** What baori leave was told. */
export interface LeaveFlags {
  readonly undo: boolean
  readonly yes: boolean
  readonly deleteCases: boolean
}

/** The person at the terminal, git, the clock and the reader of the committed marker. */
export interface LeaveSeams {
  readonly confirm?: Confirm | undefined
  readonly git: CreateSeams['git']
  readonly clock: () => Date
  readonly reader: SetAsideReader
}

/** The real seams, with the terminal question when there is one. */
export function leaveSeams(confirm: Confirm | undefined): LeaveSeams {
  return { confirm, git: gitCommitter(), clock: () => new Date(), reader: setAsideReader() }
}

/** Reads the flags of baori leave. */
export function leaveFlagsOf(args: readonly string[]): LeaveFlags {
  const flag = { type: 'boolean' } as const
  const options = { undo: flag, yes: flag, 'delete-cases': flag } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori leave has no flag --${unknown}`, usage)
  if (parsed.positionals.length > 0) throw badFlag('baori leave takes no names', usage)
  const { values } = parsed
  return {
    undo: values.undo === true,
    yes: values.yes === true,
    deleteCases: values['delete-cases'] === true,
  }
}

const casesFolder = '.baori/cases'

const hasCases = (root: string): boolean =>
  existsSync(join(root, casesFolder)) && readdirSync(join(root, casesFolder)).length > 0

/** Asks one question, or takes the flag's answer when there is no terminal. */
async function asked(
  question: string,
  flagged: boolean,
  confirm: Confirm | undefined,
): Promise<boolean> {
  if (flagged || confirm === undefined) return flagged
  return confirm(question)
}

async function deleteCasesAsked(flags: LeaveFlags, seams: LeaveSeams, io: Io): Promise<void> {
  const root = io.cwd
  if (!hasCases(root)) return
  const yes = await asked('Delete the real customer cases too?', flags.deleteCases, seams.confirm)
  if (!yes) {
    io.out(`The real customer cases stay in ${casesFolder}/, and the scrub keeps guarding them.`)
    return
  }
  rmSync(join(root, casesFolder), { recursive: true, force: true })
  io.out(`Deleted the real customer cases in ${casesFolder}/.`)
}

const readOr = (file: string): string => (existsSync(file) ? readFileSync(file, 'utf8') : '')

/** Adds the missing keep lines, so git commits the marker; gives .gitignore when it changed, to commit it too. */
function keepMarker(root: string): readonly string[] {
  const file = join(root, '.gitignore')
  const before = readOr(file)
  ensureIgnored(root)
  return readOr(file) === before ? [] : ['.gitignore']
}

const question =
  'This sets Baori aside: the project works as Paqad, and nothing else in .baori/ is deleted.'

async function setAside(flags: LeaveFlags, seams: LeaveSeams, io: Io): Promise<number> {
  const root = io.cwd
  if (!flags.yes && seams.confirm === undefined) {
    io.err(`${question} Run baori leave --yes to confirm.`)
    return 1
  }
  if (!(await asked(question, flags.yes, seams.confirm))) {
    io.err('Nothing changed. Baori is still on in this project.')
    return 1
  }
  await deleteCasesAsked(flags, seams, io)
  const keptLines = keepMarker(root)
  const at = seams.clock().toISOString()
  writeFileSync(
    join(root, SET_ASIDE_FILE),
    `Baori was set aside on ${at}. Run baori leave --undo to bring it back.\n`,
  )
  await seams.git.commit(root, [SET_ASIDE_FILE, ...keptLines], 'Move this project to Paqad')
  io.out(
    `Committed ${SET_ASIDE_FILE}. This project now works as Paqad. Run baori leave --undo to come back.`,
  )
  return 0
}

async function comeBack(root: string, seams: LeaveSeams, io: Io): Promise<number> {
  if (!(await seams.reader.isSetAside(root))) {
    io.out('Baori is not set aside in this project, so there is nothing to undo.')
    return 0
  }
  rmSync(join(root, SET_ASIDE_FILE))
  await seams.git.commit(root, [SET_ASIDE_FILE], 'Move this project back to Baori')
  io.out(`Removed ${SET_ASIDE_FILE} with a commit. Baori is back, with every other file as it was.`)
  return 0
}

/** baori leave: sets Baori aside with a committed marker; --undo brings it back (I31, AF-D129, AF-D145). */
export async function leaveCommand(flags: LeaveFlags, io: Io, seams: LeaveSeams): Promise<number> {
  const root = io.cwd
  if (!existsSync(join(root, 'baori.config.ts'))) {
    io.err(
      'There is no baori.config.ts here. Run baori leave in the app folder, for example agents/.',
    )
    return 1
  }
  if (flags.undo) return comeBack(root, seams, io)
  if (await seams.reader.isSetAside(root)) {
    io.out('Baori is already set aside in this project. Run baori leave --undo to come back.')
    return 0
  }
  return setAside(flags, seams, io)
}
