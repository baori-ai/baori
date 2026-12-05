/**
 * docs search over the signed offline docs bundle. Answers are paged with an opaque cursor. Past the bundle's expiry
 * the docs keep answering, each answer marked old with its last updated date (AF-D101 item 7).
 */
import { Buffer } from 'node:buffer'
import { mkdirSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import {
  DOCS_KEY_FILE,
  DocsRefusal,
  loadBundle,
  readOrEmpty,
  type DocsBundle,
  type DocsPage,
  type SerialStore,
} from './bundle.ts'

/** Where docs search reads from; the real files unless a test gives its own (a per-test key pair, a temp store). */
export interface DocsSource {
  readonly readKey: () => string
  readonly readBundle: () => string
  readonly serials: SerialStore
  readonly now: () => Date
}

/** One answer: a page that matched, with the date its bundle was last updated and whether it is old. */
interface DocsAnswer {
  readonly id: string
  readonly title: string
  readonly excerpt: string
  readonly old: boolean
  readonly last_updated: string
}

/** One page of answers, with next_cursor when more remain. */
export interface DocsResults {
  readonly query: string
  readonly answers: readonly DocsAnswer[]
  readonly next_cursor?: string
}

const docsPageSize = 5

const words = (query: string): string[] =>
  query
    .toLowerCase()
    .split(/[^\p{L}\p{N}_-]+/u)
    .filter((word) => word.length > 1)

const count = (text: string, word: string): number => text.toLowerCase().split(word).length - 1

const scoreOf = (page: DocsPage, terms: readonly string[]): number =>
  terms.reduce((sum, term) => sum + 3 * count(page.title, term) + count(page.text, term), 0)

const excerptOf = (page: DocsPage, terms: readonly string[]): string => {
  const lower = page.text.toLowerCase()
  const at = Math.max(
    0,
    Math.min(...terms.map((term) => lower.indexOf(term)).filter((i) => i >= 0)),
  )
  return page.text.slice(Math.max(0, at - 60), at + 140).trim()
}

interface Cursor {
  readonly q: string
  readonly s: number
  readonly o: number
}

const cursorOf = (cursor: Cursor): string =>
  Buffer.from(JSON.stringify(cursor)).toString('base64url')

/** The fields of a cursor, or none when it does not read, so an unreadable cursor is refused. */
function cursorRead(cursor: string): Partial<Cursor> {
  try {
    return JSON.parse(Buffer.from(cursor, 'base64url').toString('utf8')) as Partial<Cursor>
  } catch {
    return {}
  }
}

function offsetOf(cursor: string | undefined, query: string, serial: number): number {
  if (cursor === undefined) return 0
  const read = cursorRead(cursor)
  const offset = read.o
  if (read.q === query && read.s === serial && Number.isSafeInteger(offset) && Number(offset) > 0)
    return Number(offset)
  throw new DocsRefusal('cursor_invalid', 'That cursor is not from this docs search.')
}

/** The pages that match the query, best first, one page of answers at a time. */
function searchBundle(
  bundle: DocsBundle,
  search: { readonly query: string; readonly cursor?: string },
  now: Date,
): DocsResults {
  const terms = words(search.query)
  const offset = offsetOf(search.cursor, search.query, bundle.serial)
  const hits = bundle.pages
    .map((page) => ({ page, score: scoreOf(page, terms) }))
    .filter((hit) => hit.score > 0)
    .sort((a, b) => b.score - a.score || a.page.id.localeCompare(b.page.id))
  const old = now.getTime() > Date.parse(bundle.expires_at)
  const lastUpdated = bundle.updated_at.slice(0, 10)
  const answers = hits.slice(offset, offset + docsPageSize).map(({ page }) => ({
    id: page.id,
    title: page.title,
    excerpt: excerptOf(page, terms),
    old,
    last_updated: lastUpdated,
  }))
  const next = offset + docsPageSize
  return {
    query: search.query,
    answers,
    ...(next < hits.length
      ? { next_cursor: cursorOf({ q: search.query, s: bundle.serial, o: next }) }
      : {}),
  }
}

/** Searches the docs: the key is checked first, then the bundle, then the serial. */
export function docsSearch(
  source: DocsSource,
  search: { readonly query: string; readonly cursor?: string },
): DocsResults {
  const bundle = loadBundle(source.readBundle(), source.readKey(), source.serials)
  return searchBundle(bundle, search, source.now())
}

/** A serial store in one small file. A missing or unreadable file counts as nothing installed yet. */
export function fileSerials(path: string): SerialStore {
  return {
    read: () => {
      const value = Number.parseInt(readOrEmpty(path), 10)
      return Number.isSafeInteger(value) ? value : 0
    },
    write: (serial) => {
      mkdirSync(dirname(path), { recursive: true })
      writeFileSync(path, `${String(serial)}\n`)
    },
  }
}

/** The installed bundle, beside the key: written by scripts/docs-bundle.mjs at release. */
const DOCS_BUNDLE_FILE: string = fileURLToPath(
  new URL('../../src/docs/docs-bundle.json', import.meta.url),
)

/** The real files: the committed key, the installed bundle and the serial kept in the person's home folder. */
export function realDocsSource(): DocsSource {
  return {
    readKey: () => readOrEmpty(DOCS_KEY_FILE),
    readBundle: () => readOrEmpty(DOCS_BUNDLE_FILE),
    serials: fileSerials(join(homedir(), '.baori', 'docs-serial')),
    now: () => new Date(),
  }
}
