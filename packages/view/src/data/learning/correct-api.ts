import { confirmInBrowser } from '../../components/stepup/step-up-confirm.js'
import { caller, type Transport } from '../api.js'
import { KeyHold, keyHold } from '../key-hold.js'
import { stepUpTransport } from '../stepup/step-up.js'

/** A guard whose answer holds no records, so nothing is drawn from it. */
export const NOT_RECORDS = 'The guard did not give the remembered records.'

/** The person a record is about: what they are and their id. */
export interface Subject {
  readonly kind: string
  readonly id: string
}

/** One text a memory keeps about a person, named <memory>.<field> as the guard names it. */
export interface TextRecord {
  readonly name: string
  readonly text: string
}

/** One correction: the record, the text the person read and the text they wrote instead. */
export interface Correction {
  readonly subject: Subject
  readonly record: TextRecord
  readonly text: string
}

/** How a correction ended: corrected, or refused because the record holds a newer text by now. */
export type Corrected = { readonly corrected: true } | { readonly current: string }

/** The API of record correction. Both calls ask for step-up, because both handle a person's data. */
export interface CorrectApi {
  readonly show: (subject: Subject) => Promise<readonly TextRecord[]>
  readonly correct: (correction: Correction) => Promise<Corrected>
}

interface Shown {
  readonly records: readonly { readonly memory: string; readonly fields: object }[]
}

const isShown = (value: unknown): value is Shown =>
  typeof value === 'object' &&
  value !== null &&
  Array.isArray((value as { records?: unknown }).records)

const textsOf = ({ records }: Shown): readonly TextRecord[] =>
  records.flatMap(({ memory, fields }) =>
    Object.entries(fields).flatMap(([field, value]: [string, unknown]) =>
      typeof value === 'string' ? [{ name: `${memory}.${field}`, text: value }] : [],
    ),
  )

const currentOf = async (response: Response): Promise<string | undefined> => {
  if (response.status !== 409) return undefined
  const body = (await response
    .clone()
    .json()
    .catch(() => ({}))) as { readonly current?: unknown }
  return typeof body.current === 'string' ? body.current : undefined
}

/** Reads a refusal that carries the newer text as an answer, so the page can show that text. */
const withCurrent =
  (transport: Transport): Transport =>
  async (url, init) => {
    const response = await transport(url, init)
    const current = await currentOf(response)
    return current === undefined ? response : new Response(JSON.stringify({ current }))
  }

export function createCorrectApi(transport: Transport, hold: KeyHold = new KeyHold()): CorrectApi {
  const call = caller(withCurrent(transport), hold)
  const post = (action: string, body: object): Promise<unknown> =>
    call<unknown>(`/api/subjects/${action}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    })
  return {
    show: async (subject) => {
      const shown = await post('show', subject)
      if (!isShown(shown)) throw new Error(NOT_RECORDS)
      return textsOf(shown)
    },
    correct: async ({ subject, record, text }) => {
      const asked = { ...subject, record: record.name, text, expected: record.text }
      const answer = (await post('correct', asked)) as { readonly current?: string }
      return answer.current === undefined ? { corrected: true } : { current: answer.current }
    },
  }
}

/** guardCorrect is record correction on the guard the console is served by, with step-up on every call. */
export const guardCorrect = (): CorrectApi =>
  createCorrectApi(
    stepUpTransport((url, init) => fetch(url, init), confirmInBrowser),
    keyHold(),
  )
