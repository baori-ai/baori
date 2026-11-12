import type { Knowledge as KnowledgeClass } from '../knowledge/Knowledge.js'
import { registerFake } from './registry.js'
import { fail, reportsOf } from './reports.js'

/** A knowledge class, with the package prefix its name may carry. */
type SetOf = (new () => KnowledgeClass) & { readonly packageName?: string | undefined }

const asked = (question: unknown): string =>
  typeof question === 'string' ? `"${question}"` : 'no question'

/**
 * Sample documents of a knowledge set's connection sources, by document id as text with headings,
 * and checks of what a run searched for. A folder source works for real in fakes mode.
 */
export const Knowledge = {
  fake(cls: SetOf, documents: Readonly<Record<string, string>>): void {
    registerFake('knowledge', cls, { documents })
  },

  /** Passes when the set was searched, for a question holding these words when they are given. */
  assertSearched(cls: SetOf, words?: string): void {
    const searches = reportsOf(cls, 'search')
    if (searches.length === 0) fail(`${cls.name} was not searched.`)
    if (words === undefined) return
    const wanted = words.toLowerCase()
    const found = searches.some(
      ({ question }) => typeof question === 'string' && question.toLowerCase().includes(wanted),
    )
    if (found) return
    const seen = searches.map(({ question }) => asked(question)).join(', then ')
    fail(`${cls.name} was not searched for "${words}"; it was searched for ${seen}.`)
  },

  /** Passes when the set was not searched at all. */
  assertNotSearched(cls: SetOf): void {
    const searches = reportsOf(cls, 'search')
    if (searches.length > 0)
      fail(
        `${cls.name} was not to be searched, and it was searched for ${asked(searches[0]?.question)}.`,
      )
  },
} as const
