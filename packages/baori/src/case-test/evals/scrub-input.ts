/**
 * The scrub of a captured run's input. A value of a personal or secret field goes as a whole, wherever it stands,
 * and what the scrub detectors find in any other text goes too. The shape stays; fit-schema.ts makes the values fit.
 */
import type { ScanCount, ScanKind, Scanner } from '../../seams/scrub.js'

import {
  isJson,
  isNamedKey,
  isPrivate,
  isPrivateKey,
  itemReadings,
  keyReadings,
  readings,
} from './scrub-schema.js'
import type { Json } from './scrub-schema.js'

/** The input without personal data, and what was replaced by kind and count. */
export interface Scrubbed {
  readonly input: Record<string, unknown>
  readonly replaced: readonly ScanCount[]
}

const isPlain = (value: unknown): value is string | number | boolean =>
  ['string', 'number', 'boolean'].includes(typeof value)

/** A value of the same type that names nobody; a choice becomes the first one the schema offers. */
function madeUp(value: unknown, schema: Json): unknown {
  if (Array.isArray(schema.enum)) return schema.enum[0]
  if (typeof value === 'number') return 1
  if (typeof value === 'boolean') return false
  if (typeof value !== 'string') return value
  return 'made up'
}

/** Finds a known value in text. One of one or two letters is found as a word of its own, written the same way. */
function wordsOf(known: string): RegExp {
  const said = known.replace(/[$()*+.?[\\\]^{|}]/gu, String.raw`\$&`)
  if (known.length > 2) return new RegExp(said, 'giu')
  return new RegExp(String.raw`(?<![\p{L}\p{N}])${said}(?![\p{L}\p{N}])`, 'gu')
}

class Scrub {
  private readonly counts = new Map<ScanKind, number>()
  private readonly known = new Set<string>()
  private readonly top: Json
  private readonly scan: Scanner

  constructor(top: Json, scan: Scanner) {
    this.top = top
    this.scan = scan
  }

  get replaced(): ScanCount[] {
    return [...this.counts].map(([kind, count]) => ({ kind, count }))
  }

  /** Takes every value of a personal or secret field away, and keeps its text to look for elsewhere. */
  fields(value: unknown, schemas: readonly Json[], hidden = false): unknown {
    const secret = hidden || schemas.some(isPrivate)
    if (Array.isArray(value))
      return value.map((one, at) => this.fields(one, itemReadings(schemas, at, this.top), secret))
    if (isJson(value)) return this.record(value, schemas, secret)
    if (!secret || !isPlain(value)) return value
    if (typeof value !== 'boolean') this.remember(String(value))
    this.note('other')
    return madeUp(value, schemas.find((one) => Array.isArray(one.enum)) ?? {})
  }

  /** An object with its values taken, and with a made-up key for each key that may name somebody. */
  private record(value: Json, schemas: readonly Json[], secret: boolean): Json {
    const clean: Record<string, unknown> = {}
    let hidden = 0
    for (const [key, one] of Object.entries(value)) {
      const kept = secret ? isNamedKey(schemas, key) : !isPrivateKey(schemas, key, this.top)
      if (!kept) {
        hidden += 1
        this.remember(key)
        this.note('other')
      }
      const name = kept ? key : `made up ${String(hidden)}`
      clean[name] = this.fields(one, keyReadings(schemas, key, this.top), secret)
    }
    return clean
  }

  /** Takes what the detectors find, and every known personal value, out of the text that is left. */
  text(value: unknown, key = ''): unknown {
    if (Array.isArray(value)) return value.map((one) => this.text(one, key))
    if (isJson(value))
      return Object.fromEntries(
        Object.entries(value).map(([name, one]) => [this.clean(name), this.text(one, name)]),
      )
    if (typeof value === 'number')
      return this.known.has(String(value)) || this.found(`${key}: ${String(value)}`) ? 1 : value
    if (typeof value !== 'string') return value
    const clean = this.clean(value)
    return this.found(`${key}: ${clean}`) ? 'made up' : clean
  }

  /** Keeps a personal value to look for, and the parts of a short one, such as the first name of a full name. */
  private remember(value: string): void {
    const words = value.split(/\s+/u)
    const names = words.length > 4 ? [] : words.filter((word) => /^\p{Lu}/u.test(word))
    for (const one of [value, ...names]) if (one.trim() !== '') this.known.add(one)
  }

  private note(kind: ScanKind): void {
    this.counts.set(kind, (this.counts.get(kind) ?? 0) + 1)
  }

  private found(text: string): boolean {
    const { kinds } = this.scan(text)
    for (const { kind } of kinds) this.note(kind)
    return kinds.length > 0
  }

  private clean(text: string): string {
    let clean = text
    for (const known of [...this.known].sort((a, b) => b.length - a.length)) {
      const text = clean.replaceAll(wordsOf(known), 'made up')
      if (text !== clean) this.note('other')
      clean = text
    }
    for (const { start, end, kind } of [...this.scan(clean).spans].reverse()) {
      this.note(kind)
      clean = `${clean.slice(0, start)}made up${clean.slice(end)}`
    }
    return clean
  }
}

/** Takes the personal data out of the input of a run, read against the input schema of its plan. */
export function scrubInput(input: Json, schema: unknown, scan: Scanner): Scrubbed {
  const top = isJson(schema) ? schema : {}
  const scrub = new Scrub(top, scan)
  const clean = scrub.text(scrub.fields(input, readings(top, top))) as Record<string, unknown>
  return { input: clean, replaced: scrub.replaced }
}
