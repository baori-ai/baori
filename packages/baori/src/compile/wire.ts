import {
  ambiguousInput,
  mappingFieldMissing,
  mappingFieldUnknown,
  missingInput,
  typeMismatch,
  type FieldAt,
} from '../errors/wiring.js'
import type { Where } from '../errors/where.js'
import type { Evaluation } from './evaluate/outcome.js'
import { checkReads } from './reads.js'
import { propertiesOf, requiredOf, rootOf, schemaAt, type JsonSchema, type Scope } from './scope.js'

/** What a line reads and which context path fills each of its fields. */
export interface Wiring {
  readonly reads: readonly string[]
  readonly fields: Readonly<Record<string, string>>
}

/** A schema to fill at a line, with the line's .with mapping if it has one. */
export interface WireRequest {
  readonly where: Where
  readonly schema: JsonSchema | undefined
  readonly scope: Scope
  readonly mapping: Evaluation | undefined
}

/** Refuses a mapping that returns a field the schema lacks or misses a required one. */
export function checkFields(where: Where, schema: JsonSchema, keys: readonly string[]): void {
  const known = Object.keys(propertiesOf(schema))
  const extra = keys.find((key) => !known.includes(key))
  if (extra !== undefined) throw mappingFieldUnknown({ where, field: extra }, known)
  const missing = requiredOf(schema).find((field) => !keys.includes(field))
  if (missing !== undefined) throw mappingFieldMissing({ where, field: missing })
}

function candidates(field: string, scope: Scope): string[] {
  const keys = [...scope.keys].reverse().flatMap(([key, schema]) => {
    if (key === field) return [key]
    return Object.hasOwn(propertiesOf(schema), field) ? [`${key}.${field}`] : []
  })
  const input = Object.hasOwn(propertiesOf(scope.input), field) ? [`input.${field}`] : []
  return [...keys, ...input]
}

const typeName = (type: unknown): string => (typeof type === 'string' ? type : JSON.stringify(type))

/** One field to fill, with its schema and the context it is filled from. */
interface Need {
  readonly at: FieldAt
  readonly target: JsonSchema
  readonly scope: Scope
}

function checkType({ at, target, scope }: Need, path: string): void {
  const want = target.type
  const got = schemaAt(scope, path)?.type
  if (want === undefined || got === undefined || typeName(want) === typeName(got)) return
  throw typeMismatch(at, { path, want: typeName(want), got: typeName(got) })
}

function sourceOf(need: Need, required: boolean): [string, string][] {
  const { at, scope } = need
  const found = candidates(at.field, scope)
  if (found.length > 1) throw ambiguousInput(at, found.map(rootOf))
  const [path] = found
  if (path === undefined && required) throw missingInput(at)
  if (path !== undefined) checkType(need, path)
  return found.map((source) => [at.field, source])
}

function byName(where: Where, schema: JsonSchema, scope: Scope): Wiring {
  const required = requiredOf(schema)
  const pairs = Object.entries(propertiesOf(schema)).flatMap(([field, target]) =>
    sourceOf({ at: { where, field }, target, scope }, required.includes(field)),
  )
  return { reads: pairs.map(([, path]) => path), fields: Object.fromEntries(pairs) }
}

/** Wires a schema from the line's mapping, or by name from the one earlier source per field. */
export function wire(request: WireRequest): Wiring {
  const { where, schema, scope, mapping } = request
  if (mapping === undefined) {
    return schema === undefined ? { reads: [], fields: {} } : byName(where, schema, scope)
  }
  checkReads(where, mapping.reads, scope)
  if (schema !== undefined) checkFields(where, schema, mapping.keys)
  return { reads: mapping.reads, fields: mapping.fields }
}
