import { schemas } from '@baori/contract'

/** A JSON Schema as the compiler handles it. */
export type JsonSchema = Readonly<Record<string, unknown>>

/** An emitted step before its keys are put in order. */
export type Fields = Readonly<Record<string, unknown>>

/** What the context holds at one line: the input and the keys of earlier lines. */
export interface Scope {
  readonly input: JsonSchema
  readonly keys: ReadonlyMap<string, JsonSchema | undefined>
  readonly flowKeys: ReadonlySet<string>
  /** Inside a parallel group: the keys of the other entries, each with the id of the group. */
  readonly siblings?: ReadonlyMap<string, string>
  /** What an earlier .about() of each memory read, so remember reuses the subject recall named. */
  readonly subjects?: ReadonlyMap<string, readonly string[]>
}

/** The scope with one more key. */
export function withKey(scope: Scope, key: string, schema: JsonSchema | undefined): Scope {
  return { ...scope, keys: new Map([...scope.keys, [key, schema]]) }
}

/** The scope with the subject a memory's .about() named. */
export function withSubject(scope: Scope, subject: readonly [string, readonly string[]]): Scope {
  return { ...scope, subjects: new Map([...(scope.subjects ?? []), subject]) }
}

/** The properties of an object schema. */
export function propertiesOf(schema: JsonSchema | undefined): Readonly<Record<string, JsonSchema>> {
  const properties = schema?.properties
  return typeof properties === 'object' && properties !== null
    ? (properties as Record<string, JsonSchema>)
    : {}
}

/** The required fields of an object schema. */
export function requiredOf(schema: JsonSchema): readonly string[] {
  return Array.isArray(schema.required) ? (schema.required as string[]) : []
}

/** The first part of a context path: order.total is under order. */
export function rootOf(path: string): string {
  return path.replace(/\..*$/, '')
}

const actorSchema = (schemas.events.$defs as Record<string, JsonSchema>).actor

/** The roots every context holds beside the input: the actor the guard decides, never a step key. */
const roots: Readonly<Record<string, JsonSchema | undefined>> = { actor: actorSchema }

/** The schema at a context path such as order.total, when it is known. */
export function schemaAt(scope: Scope, path: string): JsonSchema | undefined {
  const root = rootOf(path)
  const rest = path.split('.').slice(1)
  const start = root === 'input' ? scope.input : (roots[root] ?? scope.keys.get(root))
  return rest.reduce<JsonSchema | undefined>((schema, part) => propertiesOf(schema)[part], start)
}

/** The one field of an output with exactly one, for unwrap. */
export function singleField(schema: JsonSchema): string | undefined {
  const names = Object.keys(propertiesOf(schema))
  return names.length === 1 ? names[0] : undefined
}

/** Drops the fields that are undefined or empty lists, so the plan carries only what is set. */
export function compact(fields: Fields): Fields {
  const kept = Object.entries(fields).filter(
    ([, value]) => value !== undefined && !(Array.isArray(value) && value.length === 0),
  )
  return Object.fromEntries(kept)
}
