import { cutNear, lowerFirst, moneyWords, quoted } from './words.js'

export interface SummaryHints {
  readonly currency?: string
  readonly okSaid?: string
  readonly counted?: string
  readonly named?: string
}

type Fields = Readonly<Record<string, unknown>>

const text = (fields: Fields, key: string): string | undefined => {
  const found = fields[key]
  return typeof found === 'string' ? found : undefined
}

const moneyOf = (fields: Fields, hints: SummaryHints): string | undefined => {
  const currency = text(fields, 'currency')
  const money = fields.total ?? fields.amount
  if (typeof money === 'number' && currency !== undefined) return moneyWords(money, currency)
  return typeof fields.amount === 'number' ? moneyWords(fields.amount, hints.currency) : undefined
}

const countOf = (fields: Fields, hints: SummaryHints): string | undefined => {
  if (typeof fields.count !== 'number') return undefined
  const what = hints.counted
  if (what === undefined) return `count ${String(fields.count)}`
  return `${String(fields.count)} ${fields.count === 1 ? what.replace(/s$/, '') : what}`
}

const named = (hints: SummaryHints, fallback: string): string => hints.named ?? fallback

const okOf = (fields: Fields, hints: SummaryHints, before: number): string | undefined => {
  if (typeof fields.ok !== 'boolean' || 'reason' in fields || before > 0) return undefined
  if (fields.ok) return hints.okSaid ?? 'ok'
  return hints.okSaid === undefined ? 'not ok' : `not: ${hints.okSaid}`
}

const partsOf = (fields: Fields, hints: SummaryHints): readonly string[] => {
  const id = text(fields, 'id')
  const since = text(fields, 'since')
  const reason = text(fields, 'reason')
  const parts = [
    text(fields, 'name'),
    id !== undefined && 'total' in fields ? `${named(hints, 'id')} ${id}` : undefined,
    moneyOf(fields, hints),
    text(fields, 'status'),
    since === undefined ? undefined : `${named(hints, '')} since ${since.slice(0, 4)}`.trim(),
    countOf(fields, hints),
    reason === undefined ? undefined : lowerFirst(reason),
  ].filter((part) => part !== undefined)
  const reference = text(fields, 'reference')
  return [
    ...parts,
    okOf(fields, hints, parts.length),
    reference === undefined ? undefined : `reference ${reference}`,
  ].filter((part) => part !== undefined)
}

/** A short plain summary of a step's output, read by field names. */
export const summarise = (output: unknown, hints: SummaryHints = {}): string => {
  if (output === undefined || output === null) return ''
  if (typeof output === 'string') return quoted(cutNear(output, 90))
  if (typeof output !== 'object') return JSON.stringify(output)
  return partsOf(output as Fields, hints).join(', ')
}
