/**
 * Makes the made-up values of a captured case fit the input schema of the agent: a constant, a sample of the format,
 * a number inside the bounds or a text of the right length. A field no made-up value fits is named, so a person
 * fills it in. Every value it puts in is made up here or stands in the schema, so none can be of a person.
 */
import { everyProblem } from '@baori/contract'

import { isJson, itemReadings, keyReadings, readings } from './scrub-schema.js'
import type { Json } from './scrub-schema.js'

/** A captured input as far as made-up values fit it, and each field that is left, with what its schema wants. */
export interface Fitted {
  readonly input: Record<string, unknown>
  readonly left: readonly string[]
}

const samples = [
  'made up',
  'made.up@example.com',
  'https://example.com',
  'example.com',
  '+10000000000',
  '0000000000',
  '2000-01-01',
  '2000-01-01T00:00:00Z',
  '00:00:00Z',
  '00:00',
  'P1D',
  '00000000-0000-4000-8000-000000000000',
  '192.0.2.1',
  '2001:db8::1',
]

const listed = (value: unknown): unknown[] => (Array.isArray(value) ? value : [])

/** The text of a sample, made longer or shorter as the schemas ask. */
function sized(schemas: readonly Json[]): string[] {
  const long = schemas.map(({ minLength }) => Number(minLength ?? 0))
  const short = schemas.map(({ maxLength }) => Number(maxLength ?? Infinity))
  const most = Math.min(...short)
  const least = Math.min(Math.max(0, ...long), 10_000)
  return ['made up', '0'].map((text) => text.padEnd(least, text).slice(0, most))
}

function numbers(schemas: readonly Json[]): number[] {
  const near = schemas.flatMap((one) => [
    one.minimum,
    one.maximum,
    one.multipleOf,
    Number(one.exclusiveMinimum) + 1,
    Number(one.exclusiveMaximum) - 1,
  ])
  return [1, 0, ...near.map(Number).filter(Number.isFinite)]
}

/** The values that may stand in for one that does not fit: what the schemas name themselves, then what is made up. */
function standIns(value: unknown, schemas: readonly Json[]): unknown[] {
  const named = schemas.flatMap((one) => [
    ...(Object.hasOwn(one, 'const') ? [one.const] : []),
    ...listed(one.enum),
    ...listed(one.examples),
    ...(Object.hasOwn(one, 'default') ? [one.default] : []),
  ])
  if (typeof value === 'number') return [...named, ...numbers(schemas)]
  if (typeof value === 'boolean') return [...named, true, false]
  return [...named, ...sized(schemas), ...samples]
}

/** The value a path of the input leads to, what its schemas say of it, and the input with another value there. */
class Place {
  readonly value: unknown
  readonly schemas: readonly Json[]
  private readonly input: Record<string, unknown>
  private readonly steps: readonly string[]

  constructor(input: Record<string, unknown>, path: string, top: Json) {
    this.input = input
    this.steps = path
      .split('/')
      .slice(1)
      .filter((_, at) => path !== '/' || at > 0)
      .map((step) => step.replaceAll('~1', '/').replaceAll('~0', '~'))
    let value: unknown = input
    let schemas = readings(top, top)
    for (const step of this.steps) {
      schemas = Array.isArray(value)
        ? itemReadings(schemas, Number(step), top)
        : keyReadings(schemas, step, top)
      value = (value as Json)[step]
    }
    this.value = value
    this.schemas = schemas
  }

  with(value: unknown): Record<string, unknown> {
    const copy = structuredClone(this.input)
    const last = this.steps.at(-1) ?? ''
    let at: Record<string, unknown> = copy
    for (const step of this.steps.slice(0, -1)) at = at[step] as Record<string, unknown>
    at[last] = value
    return copy
  }
}

function checkOf(schema: Json): ReturnType<typeof everyProblem> | undefined {
  try {
    return everyProblem(schema)
  } catch {
    return undefined
  }
}

/** Lays made-up values that fit over the ones that do not, and names the fields where none does. */
export function fitSchema(input: Record<string, unknown>, schema: Json): Fitted {
  const problemsOf = checkOf(schema)
  if (problemsOf === undefined)
    return { input, left: ['/ cannot be checked, as its schema cannot be read'] }
  const tried = new Set<string>()
  let whole = input
  for (;;) {
    const next = problemsOf(whole).find(({ path }) => !tried.has(path))
    if (next === undefined) break
    tried.add(next.path)
    const place = new Place(whole, next.path, schema)
    if (isJson(place.value) || Array.isArray(place.value)) continue
    whole =
      standIns(place.value, place.schemas)
        .map((value) => place.with(value))
        .find((one) => problemsOf(one).every(({ path }) => path !== next.path)) ?? whole
  }
  const left = new Map(problemsOf(whole).map(({ path, message }) => [path, message]))
  const inside = (path: string): boolean =>
    [...left.keys()].some((one) => one !== path && one.startsWith(path === '/' ? path : `${path}/`))
  return {
    input: whole,
    left: [...left].filter(([path]) => !inside(path)).map(([path, why]) => `${path} ${why}`),
  }
}
