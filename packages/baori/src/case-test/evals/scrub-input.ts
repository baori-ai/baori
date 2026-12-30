/**
 * The scrub of a captured run's input. A value of a personal or secret field goes as a whole, wherever it stands,
 * and what the scrub detectors find in any other text goes too. The shape stays, so the case still fits the agent.
 */
import type { ScanCount, ScanKind, Scanner } from '../../seams/scrub.js'

type Json = Readonly<Record<string, unknown>>

/** The input without personal data, and what was replaced by kind and count. */
export interface Scrubbed {
  readonly input: Record<string, unknown>
  readonly replaced: readonly ScanCount[]
}

const isJson = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const isPrivate = (schema: Json): boolean =>
  schema.dataClass === 'personal' || schema.dataClass === 'secret'

/** A value of the same type that names nobody; a choice becomes the first one the schema offers. */
function madeUp(value: unknown, schema: Json): unknown {
  if (Array.isArray(schema.enum)) return schema.enum[0]
  if (typeof value === 'number') return 1
  if (typeof value !== 'string') return value
  return 'made up'
}

/** The parts of a schema a value may be read against: itself, what it points at and its branches. */
function readings(schema: unknown, top: Json): Json[] {
  if (!isJson(schema)) return []
  const name = typeof schema.$ref === 'string' ? schema.$ref.split('/').at(-1) : undefined
  const pointed = name === undefined || !isJson(top.$defs) ? [] : readings(top.$defs[name], top)
  const branches = [schema.anyOf, schema.oneOf, schema.allOf]
    .flatMap((list): unknown[] => (Array.isArray(list) ? list : []))
    .flatMap((one) => readings(one, top))
  return [schema, ...pointed, ...branches]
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
    if (Array.isArray(value)) {
      const items = schemas.flatMap(({ items: item }) => readings(item, this.top))
      return value.map((one) => this.fields(one, items, secret))
    }
    if (isJson(value))
      return Object.fromEntries(
        Object.entries(value).map(([key, one]) => [
          key,
          this.fields(one, this.under(schemas, key), secret),
        ]),
      )
    if (!secret || (typeof value !== 'string' && typeof value !== 'number')) return value
    this.remember(String(value))
    this.note('other')
    return madeUp(value, schemas.find((one) => Array.isArray(one.enum)) ?? {})
  }

  /** Takes what the detectors find, and every known personal value, out of the text that is left. */
  text(value: unknown, key = ''): unknown {
    if (Array.isArray(value)) return value.map((one) => this.text(one, key))
    if (isJson(value))
      return Object.fromEntries(
        Object.entries(value).map(([name, one]) => [this.clean(name), this.text(one, name)]),
      )
    if (typeof value === 'number') return this.found(`${key}: ${String(value)}`) ? 1 : value
    if (typeof value !== 'string') return value
    const clean = this.clean(value)
    return this.found(`${key}: ${clean}`) ? 'made up' : clean
  }

  /** Keeps a personal value to look for, and the parts of a short one, such as the first name of a full name. */
  private remember(value: string): void {
    const words = value.split(/\s+/u)
    const names = words.length > 4 ? [] : words.filter((word) => /^\p{Lu}/u.test(word))
    for (const one of [value, ...names]) if (one.length > 2) this.known.add(one)
  }

  private under(schemas: readonly Json[], key: string): Json[] {
    return schemas.flatMap(({ properties, additionalProperties }) =>
      readings(
        isJson(properties) && key in properties ? properties[key] : additionalProperties,
        this.top,
      ),
    )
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
      if (clean.toLowerCase().includes(known.toLowerCase())) this.note('other')
      clean = clean.replaceAll(
        new RegExp(known.replace(/[$()*+.?[\\\]^{|}]/gu, String.raw`\$&`), 'giu'),
        'made up',
      )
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
