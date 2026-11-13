import { numberOf, refOf, stringOf, type Value } from '../reduce-approval.js'
import type { RunState } from '../run-state.js'

export type NotebookVerb = 'recall' | 'remember' | 'forget'

/** One memory line as the notebook draws it: never the subject id, only its kind. */
export interface NotebookLine {
  readonly path: string
  readonly memory: string
  readonly verb: NotebookVerb
  readonly subjectKind?: string
  readonly fields: readonly string[]
  readonly dataClasses: Readonly<Record<string, string>>
  readonly untrusted: readonly string[]
  readonly defaults: boolean
  readonly wouldRemember: boolean
  readonly marker: boolean
  readonly store?: string
  readonly keepDays?: number
  readonly lastWritten?: number
}

export interface ShelfPassage {
  readonly id: string
  readonly version: string
  readonly source?: string
  readonly dataClass?: string
}

/** What a search or its shaping cost, in money and tokens, as the guard metered it. */
export interface ShelfCost {
  readonly amount?: number
  readonly currency?: string
  readonly tokensIn?: number
}

/** A result a model shaped from the chosen passages: by which model, from how many sources, at what cost. */
export interface ShelfShaped {
  readonly shaped: boolean
  readonly sources: number
  readonly model?: string
  readonly cost?: ShelfCost
}

/** One search as the bookshelf draws it: the set and each passage by its source, never the question. */
export interface ShelfSearch {
  readonly path: string
  readonly set: string
  readonly subjectKind?: string
  readonly search?: string
  readonly store?: string
  readonly passages: readonly ShelfPassage[]
  readonly cost?: ShelfCost
  readonly shaped?: ShelfShaped
}

export interface ShelfSync {
  readonly set: string
  readonly documents: number
  readonly passages: number
  readonly removed: number
  readonly possiblyPersonal?: number
}

const names = (value: unknown): string[] =>
  Array.isArray(value) ? value.filter((name): name is string => typeof name === 'string') : []

const classesOf = (value: unknown): Record<string, string> =>
  typeof value === 'object' && value !== null
    ? Object.fromEntries(
        Object.entries(value).filter(
          (entry): entry is [string, string] => typeof entry[1] === 'string',
        ),
      )
    : {}

const optional = <K extends string, T>(key: K, value: T | undefined): Partial<Record<K, T>> =>
  (value === undefined ? {} : { [key]: value }) as Partial<Record<K, T>>

const dateOf = (value: Value, key: string): number | undefined => {
  const at = Date.parse(stringOf(value, key) ?? '')
  return Number.isNaN(at) ? undefined : at
}

const lineOf = (verb: NotebookVerb, value: Value, path: string): NotebookLine => ({
  path,
  memory: stringOf(value, 'memory') ?? 'memory',
  verb,
  fields: names(value.fields),
  dataClasses: classesOf(value.dataClasses),
  untrusted: names(value.untrusted),
  defaults: value.defaults === true,
  wouldRemember: value.wouldRemember === true,
  marker: value.marker === true,
  ...optional('subjectKind', stringOf(value, 'subjectKind')),
  ...optional('store', stringOf(value, 'store')),
  ...optional('keepDays', numberOf(value, 'keepDays')),
  ...optional('lastWritten', dateOf(value, 'lastWritten')),
})

/** A memory event: one more line in the notebook beside the flow. */
export const memoryLine =
  (verb: NotebookVerb) =>
  (run: RunState, value: Value): RunState => {
    const path = refOf(value)?.path ?? ''
    return { ...run, notebook: [...(run.notebook ?? []), lineOf(verb, value, path)] }
  }

const passageOf = (value: unknown): ShelfPassage[] => {
  if (typeof value !== 'object' || value === null) return []
  const held = value as Value
  const id = stringOf(held, 'id')
  if (id === undefined) return []
  return [
    {
      id,
      version: stringOf(held, 'version') ?? '',
      ...optional('source', stringOf(held, 'source')),
      ...optional('dataClass', stringOf(held, 'dataClass')),
    },
  ]
}

const costOf = (value: unknown): ShelfCost | undefined => {
  if (typeof value !== 'object' || value === null) return undefined
  const held = value as Value
  const money = (typeof held.money === 'object' && held.money !== null ? held.money : {}) as Value
  return {
    ...optional('amount', numberOf(money, 'amount')),
    ...optional('currency', stringOf(money, 'currency')),
    ...optional('tokensIn', numberOf(held, 'tokensIn')),
  }
}

const shapedOf = (value: unknown): ShelfShaped | undefined => {
  if (typeof value !== 'object' || value === null) return undefined
  const held = value as Value
  return {
    shaped: held.shaped === true,
    sources: numberOf(held, 'sources') ?? 0,
    ...optional('model', stringOf(held, 'model')),
    ...optional('cost', costOf(held.cost)),
  }
}

/** A knowledge.searched event: the search on the bookshelf with each passage it used. */
export const searched = (run: RunState, value: Value): RunState => {
  const passages = Array.isArray(value.passages) ? value.passages.flatMap(passageOf) : []
  const search: ShelfSearch = {
    path: refOf(value)?.path ?? '',
    set: stringOf(value, 'set') ?? 'knowledge',
    passages,
    ...optional('subjectKind', stringOf(value, 'subjectKind')),
    ...optional('search', stringOf(value, 'search')),
    ...optional('store', stringOf(value, 'store')),
    ...optional('cost', costOf(value.cost)),
    ...optional('shaped', shapedOf(value.shaping)),
  }
  return { ...run, bookshelf: [...(run.bookshelf ?? []), search] }
}

/** A knowledge.synced event: the counts of a set read in, kept beside the bookshelf. */
export const synced = (run: RunState, value: Value): RunState => {
  const sync: ShelfSync = {
    set: stringOf(value, 'set') ?? 'knowledge',
    documents: numberOf(value, 'documents') ?? 0,
    passages: numberOf(value, 'passages') ?? 0,
    removed: numberOf(value, 'removed') ?? 0,
    ...optional('possiblyPersonal', numberOf(value, 'possiblyPersonal')),
  }
  return { ...run, shelfSynced: [...(run.shelfSynced ?? []), sync] }
}
