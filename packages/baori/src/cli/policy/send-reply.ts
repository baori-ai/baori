import type { BuildError } from '../../errors/BuildError.js'
import { policySendRefused } from '../../seams/errors.js'

const codePattern = /^[a-z][a-z0-9-]{0,62}$/u
const longest = 300
const noReason =
  'The runtime gave no reason. Check the address and that it runs a current connector.'

const plain = (value: unknown): string =>
  typeof value === 'string' ? value.replace(/\s+/gu, ' ').trim().slice(0, longest) : ''

const bodyOf = async (response: Response): Promise<Record<string, unknown>> => {
  try {
    const parsed: unknown = JSON.parse(await response.text())
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : {}
  } catch {
    return {}
  }
}

const codeIn = (value: unknown): string =>
  typeof value === 'string' && codePattern.test(value) ? value : ''

/** The refusal of the runtime: its own code, its chain code when it has one, and its sentence, cleaned. */
function refusalOf(body: Record<string, unknown>, status: number): BuildError {
  const named = codeIn(body.code)
  const chain = codeIn(body.chain_code)
  const code = named === '' ? `http-${String(status)}` : named
  const shown = chain === '' ? code : `${code} (${chain})`
  const said = plain(body.sentence)
  const sentence = said === '' ? noReason : said
  return policySendRefused(shown, /[.!?]$/u.test(sentence) ? sentence : `${sentence}.`)
}

/** What the runtime said to a policy: a sentence for the person, or the refusal with its own code and sentence. */
export async function answerOf(response: Response, sequence: number): Promise<string> {
  const number = String(sequence)
  if (response.status === 201)
    return `The runtime stored trust policy sequence ${number}. It applies to the next release it checks.`
  if (response.status === 200)
    return `The runtime already holds trust policy sequence ${number}, so nothing changed.`
  throw refusalOf(await bodyOf(response), response.status)
}
