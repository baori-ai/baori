/**
 * baori erase subject <kind> <id>: erases one end customer everywhere on the connected server (I32). The person sees
 * what will be erased, confirms once, signs one request (a test key for production is refused) and reads the
 * receipt. The kind and id go to the server inside the signed request only; nothing printed here names them.
 */
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { eraseSubjectOnServer } from '../../erase/index.js'
import type { Io } from '../io.js'
import { confirmedOnce, environmentOf, type EraseSeams } from './erase-command.js'

/** The usage of baori erase subject, for its refusals and its help. */
export const usage =
  'baori erase subject <kind> <id> [--env <name>] [--yes], such as: email ana@example.com'
const kindName = /^[a-z][a-z0-9_-]{0,31}$/u
const idText = /^[^\p{Cc}]{1,256}$/u

/** What baori erase subject was told. */
export interface SubjectEraseFlags {
  readonly kind: string
  readonly id: string
  readonly environment: string
  readonly yes: boolean
}

/** Reads the flags of baori erase subject: the subject's kind and id, --env and --yes. */
export function subjectEraseFlagsOf(args: readonly string[]): SubjectEraseFlags {
  const options = { yes: { type: 'boolean' }, env: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined) throw badFlag(`baori erase subject has no flag --${unknown}`, usage)
  const [what, kind, id, ...more] = parsed.positionals
  if (what !== 'subject') throw badFlag('baori erase subject starts with the word subject', usage)
  if (kind === undefined || id === undefined)
    throw badFlag("baori erase subject needs the subject's kind and id", usage)
  if (more.length > 0) throw badFlag('baori erase subject takes one subject', usage)
  if (!kindName.test(kind))
    throw badFlag('The kind is a short lowercase name, such as email or customer', usage)
  if (!idText.test(id)) throw badFlag('The id is one line of at most 256 characters', usage)
  const environment = environmentOf(parsed.values.env, usage)
  return { kind, id, environment, yes: parsed.values.yes === true }
}

const whatGoes =
  'memory records, runs and their files, knowledge documents, entry versions, learning cases, the Brain picture, run logs, shadow answers, held test messages, people documents and every other store that registered itself on the server'

/** baori erase subject: shows what goes, asks once, then signs, sends and prints the receipt. */
export async function eraseSubjectCommand(
  flags: SubjectEraseFlags,
  io: Io,
  seams: EraseSeams,
): Promise<number> {
  const question = `This permanently erases everything ${flags.environment} holds about this ${flags.kind}: ${whatGoes}.`
  if (!(await confirmedOnce(question, io, { yes: flags.yes, confirm: seams.confirm }))) return 1
  if (flags.yes) io.out(question)
  if (seams.remote === undefined) {
    io.err('baori erase subject needs the connected server, and this run has no road to it.')
    return 1
  }
  const answer = await eraseSubjectOnServer(
    { ...seams.remote, root: io.cwd, environment: flags.environment, say: io.out },
    { kind: flags.kind, id: flags.id },
  )
  return answer.report.parts.some(({ failed }) => failed > 0) ? 1 : 0
}
