import type { StandardJSONSchemaV1 } from '@standard-schema/spec'

import { invalidSchema, missingProperty } from '../errors/declarations.js'
import type { JsonSchema } from './scope.js'

/** The class and property a schema belongs to. */
export interface SchemaOwner {
  readonly cls: string
  readonly property: string
}

/**
 * Which side of a schema to convert (RL-d010): `input` for a value the guard receives, such as an agent, tool or AI
 * step input, where a `.default()` field may be left out; `output` for a value a step produces, where it is present.
 */
export type SchemaSide = 'input' | 'output'

function hasJsonSchema(value: unknown, side: SchemaSide): value is StandardJSONSchemaV1 {
  if (typeof value !== 'object' || value === null || !('~standard' in value)) return false
  const props = value['~standard'] as Partial<StandardJSONSchemaV1.Props>
  return typeof props.jsonSchema?.[side] === 'function'
}

/** Keywords whose value is data, not a schema, so `closed` leaves it as written. */
const DATA_KEYWORDS = new Set(['const', 'default', 'enum', 'examples'])

/**
 * Closes every object of a zod input schema that does not say what extra keys do. On the input side zod leaves
 * `additionalProperties` out of a plain z.object, which strips unknown keys rather than passing them on, so the guard
 * keeps refusing them; a z.strictObject already says false and a z.looseObject says {} and stays open.
 */
function closed(node: unknown): unknown {
  if (Array.isArray(node)) return (node as unknown[]).map(closed)
  if (typeof node !== 'object' || node === null) return node
  const entries = Object.entries(node as Record<string, unknown>).map(([key, child]) => [
    key,
    DATA_KEYWORDS.has(key) ? child : closed(child),
  ])
  const shape = Object.fromEntries(entries) as Record<string, unknown>
  if ('properties' in shape && !('additionalProperties' in shape))
    shape.additionalProperties = false
  return shape
}

/** Converts one side of a class's schema through Standard JSON Schema, refusing what it cannot represent. */
export function convertSchema(value: unknown, owner: SchemaOwner, side: SchemaSide): JsonSchema {
  if (value === undefined) throw missingProperty(owner.cls, owner.property)
  if (!hasJsonSchema(value, side)) {
    throw invalidSchema(owner.cls, owner.property, 'it has no Standard JSON Schema interface')
  }
  try {
    const json = value['~standard'].jsonSchema[side]({ target: 'draft-2020-12' })
    const schema = Object.fromEntries(Object.entries(json).filter(([key]) => key !== '$schema'))
    const strips = side === 'input' && value['~standard'].vendor === 'zod'
    return strips ? (closed(schema) as JsonSchema) : schema
  } catch (error) {
    const reason = error instanceof Error ? error.message : 'the converter refused it'
    throw invalidSchema(owner.cls, owner.property, reason)
  }
}
