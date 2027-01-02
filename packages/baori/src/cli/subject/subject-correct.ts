import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { guardHeaders, sentenceIn } from '../guard/guard-call.js'
import type { Io } from '../io.js'

/** One correction: the subject, the memory record as <memory>.<field>, its new text, and the guard to send it to. */
export interface CorrectFlags {
  readonly kind: string
  readonly id: string
  readonly record: string
  readonly text: string
  readonly url: string
  readonly key?: string
}

/** The usage of baori subject:correct, for its refusals and its help. */
export const correctUsage: string =
  'baori subject:correct <kind> <id> --record <memory>.<field> --text <text> ' +
  '--url <the guard baori dev printed> [--key <a key holding personal-data>]'

const options = {
  record: { type: 'string' },
  text: { type: 'string' },
  url: { type: 'string' },
  key: { type: 'string' },
} as const

const needed = (value: unknown, flag: string): string => {
  if (typeof value !== 'string' || value.trim() === '')
    throw badFlag(`baori subject:correct needs --${flag}`, correctUsage)
  return value
}

/** The subject, record, text and guard subject:correct was given. */
export function correctFlagsOf(args: readonly string[]): CorrectFlags {
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const unknown = Object.keys(parsed.values).find((name) => !(name in options))
  if (unknown !== undefined)
    throw badFlag(`baori subject:correct has no flag --${unknown}`, correctUsage)
  const [kind, id, ...more] = parsed.positionals
  if (kind === undefined || id === undefined)
    throw badFlag("baori subject:correct needs the subject's kind and id", correctUsage)
  if (more.length > 0) throw badFlag('baori subject:correct takes one subject', correctUsage)
  const { key } = parsed.values
  return {
    kind,
    id,
    record: needed(parsed.values.record, 'record'),
    text: needed(parsed.values.text, 'text'),
    url: needed(parsed.values.url, 'url'),
    ...(typeof key === 'string' ? { key } : {}),
  }
}

/**
 * baori subject:correct: replaces the text of one field of one memory record about a subject, keeping no copy of the
 * old text in the record or its kept versions (run history is reached by subject:erase, not here). Only a key holding personal-data, or the dev key in fakes mode, reaches it.
 */
export async function subjectCorrectCommand(flags: CorrectFlags, io: Io): Promise<number> {
  const answer = await fetch(new URL('/api/subjects/correct', flags.url), {
    method: 'POST',
    headers: guardHeaders(flags.key),
    body: JSON.stringify({
      kind: flags.kind,
      id: flags.id,
      record: flags.record,
      text: flags.text,
    }),
  })
  const body: unknown = await answer.json()
  if (!answer.ok) {
    io.err(sentenceIn(body) ?? `The guard answered ${String(answer.status)}.`)
    return 1
  }
  const corrected =
    typeof body === 'object' && body !== null && 'corrected' in body ? body.corrected : undefined
  io.out(`Corrected ${typeof corrected === 'string' ? corrected : flags.record}.`)
  return 0
}
