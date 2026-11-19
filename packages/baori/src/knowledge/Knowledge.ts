import { camelCase, sentenceCase } from '../names.js'
import type { DataClass } from '../steps/types.js'
import type { SourceLine } from './sources.js'

/**
 * A set of documents an agent searches with .search(...).for(...). Name the class as a noun for
 * what is kept, such as Policies. Everything a search returns is untrusted, with no exception.
 */
export class Knowledge {
  /** The package a knowledge class ships in; its grant name then carries the prefix: acme/policies. */
  static readonly packageName: string | undefined = undefined

  readonly key: string = camelCase(this.constructor.name)
  readonly title: string = sentenceCase(this.constructor.name)
  /** Where the documents come from: one source or a list. */
  readonly from: SourceLine | readonly SourceLine[] | undefined = undefined
  /** The data class of everything in the set; a source or document may only be stricter. */
  readonly dataClass: DataClass = 'internal'
  /** One sentence saying why the set exists, for the evidence pack. */
  readonly purpose: string | undefined = undefined
  /** The budget of one search, in KB. */
  readonly maxKb: number = 2
  /**
   * The embedding model the set is pinned to, as '<driver>:<id>', such as
   * 'openai:text-embedding-3-small'. Unset searches by words only. The sync does not yet re-read a set
   * whose model changed (TD-01M7AQ8TP1SJ5C8BKCFR88X0NY).
   */
  readonly embedding: string | undefined = undefined
  /** The model list of config/models.ts that shapes a search's passages. Unset shapes them by code. */
  readonly modelShaping: string | undefined = undefined
  /** A personal set may be embedded, after the sync report flags it and the go-ahead is given. */
  readonly personalEmbedding: boolean = false
  /**
   * Where a question is answered: 'index', the knowledge index a sync fills, or 'source', each
   * connection source's own search, reading only what matched.
   */
  readonly search: 'index' | 'source' = 'index'
}
