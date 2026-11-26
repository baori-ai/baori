/**
 * The release document (C8) and its exact bytes. Its id is a ULID of its time and of the digest of what it says, so the
 * same inputs at the same time give the same bytes; what it says, without its id, time, number and previous, is the
 * content two releases are compared on before a second one is written.
 */
import { createHash } from 'node:crypto'

import type { Release } from '@baori/contract'

import { ulidOf } from './ulid.js'

/** The release schema version this laptop writes. */
export const releaseSchemaVersion = '1.1.0'

/** Where a release sits in its chain. */
export interface Chain {
  readonly sequence: number
  readonly previous: string | null
  readonly createdAt: Date
}

/** What the release says: everything but its id, time and place in the chain. */
export type Content = Pick<
  Release,
  | 'project'
  | 'source'
  | 'builder'
  | 'targets'
  | 'source_build'
  | 'projection'
  | 'gate'
  | 'trust_policy'
>

const ASIDE: ReadonlySet<string> = new Set([
  'schema_version',
  'doc_type',
  'release_id',
  'sequence',
  'previous',
  'created_at',
])

const canonical = (value: unknown): unknown => {
  if (Array.isArray(value)) return value.map(canonical)
  if (typeof value !== 'object' || value === null) return value
  return Object.fromEntries(
    Object.keys(value)
      .sort()
      .map((key) => [key, canonical((value as Record<string, unknown>)[key])]),
  )
}

/** The digest of what a release says, the same whatever order its fields were written in. */
export function contentDigestOf(release: object): Buffer {
  const content = Object.entries(release).filter(([key]) => !ASIDE.has(key))
  return createHash('sha256')
    .update(JSON.stringify(canonical(Object.fromEntries(content))))
    .digest()
}

/**
 * Whether two releases were made from the same inputs: the same content, leaving out the authors, which follow from
 * the commit and the release before it.
 */
export function sameInputs(a: Release, b: Release): boolean {
  const unsigned = (release: Release): Buffer =>
    contentDigestOf({ ...release, source: { ...release.source, authors: undefined } })
  return unsigned(a).equals(unsigned(b))
}

/** The release document of the content at its place in the chain. */
export function releaseOf(content: Content, chain: Chain): Release {
  const at = chain.createdAt
  return {
    schema_version: releaseSchemaVersion,
    doc_type: 'baori.release',
    release_id: `R-${ulidOf(at.getTime(), contentDigestOf(content))}`,
    sequence: chain.sequence,
    previous: chain.previous,
    created_at: at.toISOString(),
    ...content,
  }
}

/** The exact bytes of a release: the bytes that are signed, written and digested. */
export function releaseBytesOf(release: Release): Uint8Array {
  return new TextEncoder().encode(`${JSON.stringify(release, null, 2)}\n`)
}
