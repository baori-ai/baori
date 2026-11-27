/**
 * Cursor paging for tools/list and every *_list or search tool. A cursor is opaque to the caller: it names the list it
 * came from and where the next page starts. A cursor from another list or a made-up one is refused.
 */
import { Buffer } from 'node:buffer'

/** One page of a list, with next_cursor when more remain. */
export interface Page<T> {
  readonly items: readonly T[]
  readonly next_cursor?: string
}

interface Mark {
  readonly l: string
  readonly o: number
}

const encode = (mark: Mark): string => Buffer.from(JSON.stringify(mark)).toString('base64url')

function markOf(cursor: string): Partial<Mark> {
  try {
    return JSON.parse(Buffer.from(cursor, 'base64url').toString('utf8')) as Partial<Mark>
  } catch {
    return {}
  }
}

function offsetOf(cursor: string | undefined, list: string): number | undefined {
  if (cursor === undefined) return 0
  const mark = markOf(cursor)
  const offset = mark.o
  return mark.l === list && Number.isSafeInteger(offset) && Number(offset) > 0
    ? Number(offset)
    : undefined
}

/** The page a cursor points at, or undefined when the cursor is not from this list or is past its end. */
export function pageOf<T>(
  items: readonly T[],
  at: { readonly list: string; readonly cursor?: string | undefined },
  size: number,
): Page<T> | undefined {
  const offset = offsetOf(at.cursor, at.list)
  if (offset === undefined || (offset > 0 && offset >= items.length)) return undefined
  const next = offset + size
  return {
    items: items.slice(offset, next),
    ...(next < items.length ? { next_cursor: encode({ l: at.list, o: next }) } : {}),
  }
}
