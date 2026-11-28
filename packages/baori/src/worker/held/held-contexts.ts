import { createHash } from 'node:crypto'

import type { Fields } from '../messages.js'

/** The most contexts the front holds for one run; the oldest goes first. */
export const heldPerRun = 16

/** The most bytes of context text the front holds across every run; the oldest goes first. */
export const heldBytes: number = 128 * 1024 * 1024

/** One held context: its values, the run it belongs to and the UTF-8 byte size of its text. */
interface Held {
  readonly run: string
  readonly values: Fields
  readonly size: number
}

/** What a call names: the run, and the digest of the context the guard sent once. */
export interface Named {
  readonly run: string
  readonly digest: string
}

const isObject = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const keyOf = ({ run, digest }: Named): string => `${run}\n${digest}`

/** The hex SHA-256 of the text's UTF-8 bytes, the way the guard made the digest. */
export const digestOf = (text: string): string => createHash('sha256').update(text).digest('hex')

/** What a call names as its held context, or undefined when it names none or names it in the wrong shape. */
export function namedIn(body: Fields): Named | undefined {
  const held = body.held
  if (!isObject(held) || typeof held.run !== 'string' || typeof held.digest !== 'string')
    return undefined
  return { run: held.run, digest: held.digest }
}

/**
 * The contexts the front holds for the guard's item calls (FR-18, INV-11): by run and digest, each
 * checked against the digest of the bytes the front got, bounded by count per run and by bytes in
 * all with the oldest dropped first, and dropped with the run's drive. A call only ever reads a
 * context of the run it names.
 */
export class HeldContexts {
  private readonly held = new Map<string, Held>()
  private bytes = 0
  private readonly limit: number

  constructor(limit: number = heldBytes) {
    this.limit = limit
  }

  /** Holds a context when its text is a JSON object whose digest is the one named; says whether it did. */
  hold(body: Fields): boolean {
    const { run, digest, text } = body
    if (typeof run !== 'string' || typeof digest !== 'string' || typeof text !== 'string')
      return false
    const size = Buffer.byteLength(text, 'utf8')
    if (run === '' || size > this.limit || digestOf(text) !== digest) return false
    const values = parsedObject(text)
    if (values === undefined) return false
    const key = keyOf({ run, digest })
    this.forget(key)
    this.held.set(key, { run, values, size })
    this.bytes += size
    this.bound(run)
    return true
  }

  /** The full context of a call: the held one it names with what the call carries laid over it. */
  joined(named: Named, own: unknown): Fields | undefined {
    const held = this.held.get(keyOf(named))
    if (held?.run !== named.run) return undefined
    return { ...held.values, ...(isObject(own) ? own : {}) }
  }

  /** Drops every context held for a run. */
  drop(run: string): void {
    for (const [key, held] of this.held) if (held.run === run) this.forget(key)
  }

  /** How many contexts are held, for a test. */
  get size(): number {
    return this.held.size
  }

  private forget(key: string): void {
    const held = this.held.get(key)
    if (held === undefined) return
    this.held.delete(key)
    this.bytes -= held.size
  }

  private bound(run: string): void {
    const ofRun = [...this.held].filter(([, held]) => held.run === run)
    for (const [key] of ofRun.slice(0, Math.max(0, ofRun.length - heldPerRun))) this.forget(key)
    for (const key of this.held.keys()) {
      if (this.bytes <= this.limit) break
      this.forget(key)
    }
  }
}

function parsedObject(text: string): Fields | undefined {
  try {
    const value: unknown = JSON.parse(text)
    return isObject(value) ? value : undefined
  } catch {
    return undefined
  }
}
