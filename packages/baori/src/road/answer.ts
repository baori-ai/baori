/** What the server said, read for a person: its answer to a send, and the list of approved releases. */
import { roadError } from '../errors/road/road.js'
import type { ApprovedRelease, RoadAnswer } from '../seams/road.js'

const accepted: Readonly<Record<number, string>> = {
  200: 'The server already holds this, so nothing changed.',
  201: 'The server stored it.',
}

/** The JSON of a reply, or nothing when it is not JSON. */
export async function jsonOf(response: Response): Promise<unknown> {
  try {
    return JSON.parse(await response.text())
  } catch {
    return undefined
  }
}

const objectOf = (value: unknown): Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {}

const codeOf = (body: Record<string, unknown>): string | undefined =>
  typeof body.code === 'string' && /^[a-z][a-z0-9-]{0,62}$/u.test(body.code) ? body.code : undefined

const plain = (value: unknown): string =>
  typeof value === 'string' ? value.replace(/\s+/gu, ' ').trim().slice(0, 300) : ''

/** The server's answer to a send: its own sentence and code on a refusal, a plain sentence on an acceptance. */
export async function answerFrom(response: Response): Promise<RoadAnswer> {
  const { status } = response
  const body = objectOf(await jsonOf(response))
  const said = plain(body.sentence)
  if (status === 200 || status === 201)
    return { status, sentence: said || (accepted[status] ?? '') }
  const code = codeOf(body)
  const sentence = said === '' ? `The server refused it with status ${String(status)}.` : said
  return {
    status,
    ...(code === undefined ? {} : { code }),
    sentence: /[.!?]$/u.test(sentence) ? sentence : `${sentence}.`,
  }
}

/** The failed answer of a read, as the refusal a person reads. */
export async function refusalOf(response: Response): Promise<Error> {
  const answer = await answerFrom(response)
  return roadError('road-refused', answer.sentence, answer.code)
}

/** The approved releases of an answer: a list, or an object holding one, each with its digest and date. */
export function releasesIn(body: unknown): ApprovedRelease[] {
  const held = objectOf(body)
  const list = Array.isArray(body) ? body : (held.releases ?? held.approved)
  if (!Array.isArray(list)) return []
  return list.flatMap((item: unknown) => {
    const one = objectOf(item)
    const digest = one.release_digest ?? one.digest
    const at = one.approved_at
    if (typeof digest !== 'string' || typeof at !== 'string') return []
    return [{ releaseDigest: digest, approvedAt: at, serving: one.serving === true }]
  })
}

/** The count of failed tries an answer carries, or none. */
export function triesIn(body: unknown): number {
  const tries = objectOf(body).failed_tries
  return typeof tries === 'number' && Number.isSafeInteger(tries) && tries >= 0 ? tries : 0
}
