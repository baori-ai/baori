import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { guardHeaders as headersOf, sentenceIn } from '../guard/guard-call.js'
import type { Io } from '../io.js'

/** What subject:show and subject:erase do on the guard. */
export type SubjectAction = 'show' | 'erase'

/** One subject, the guard that keeps it, and the key that may reach it. */
export interface SubjectFlags {
  readonly action: SubjectAction
  readonly kind: string
  readonly id: string
  readonly url: string
  readonly key?: string
}

/** The usage of baori subject:show and baori subject:erase, for their refusals and their help. */
export const usageOf = (action: SubjectAction): string =>
  `baori subject:${action} <kind> <id> --url <the guard baori dev printed> [--key <a key holding personal-data>]`

/** The subject and the guard a subject command was given. */
export function subjectFlagsOf(action: SubjectAction, args: readonly string[]): SubjectFlags {
  const options = { url: { type: 'string' }, key: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const usage = usageOf(action)
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined)
    throw badFlag(`baori subject:${action} has no flag --${unknown}`, usage)
  const [kind, id, ...more] = parsed.positionals
  if (kind === undefined || id === undefined) {
    throw badFlag(`baori subject:${action} needs the subject's kind and id`, usage)
  }
  if (more.length > 0) throw badFlag(`baori subject:${action} takes one subject`, usage)
  const { url, key } = parsed.values
  if (typeof url !== 'string') throw badFlag(`baori subject:${action} needs --url`, usage)
  return { action, kind, id, url, ...(typeof key === 'string' ? { key } : {}) }
}

/**
 * baori subject:show and baori subject:erase: everything the guard keeps about one subject, or all of it erased,
 * run content and knowledge documents included. Only a key holding personal-data, or the dev key in fakes mode,
 * reaches either.
 */
export async function subjectCommand(flags: SubjectFlags, io: Io): Promise<number> {
  const guard = new URL(`/api/subjects/${flags.action}`, flags.url)
  const answer = await fetch(guard, {
    method: 'POST',
    headers: headersOf(flags.key),
    body: JSON.stringify({ kind: flags.kind, id: flags.id }),
  })
  const body: unknown = await answer.json()
  if (!answer.ok) {
    io.err(sentenceIn(body) ?? `The guard answered ${String(answer.status)}.`)
    return 1
  }
  io.out(JSON.stringify(body, null, 2))
  for (const note of notesIn(body)) io.err(note)
  return 0
}

/** The sentences an erase answer carries about what it could not reach, such as records under older memory keys. */
export function notesIn(body: unknown): readonly string[] {
  if (typeof body !== 'object' || body === null || !('notes' in body)) return []
  const { notes } = body
  return Array.isArray(notes)
    ? notes.filter((note): note is string => typeof note === 'string')
    : []
}
