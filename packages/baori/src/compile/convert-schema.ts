import type { StandardJSONSchemaV1 } from '@standard-schema/spec'

import { invalidSchema, missingProperty } from '../errors/declarations.js'
import type { JsonSchema } from './scope.js'

/** The class and property a schema belongs to. */
export interface SchemaOwner {
  readonly cls: string
  readonly property: string
}

function hasJsonSchema(value: unknown): value is StandardJSONSchemaV1 {
  if (typeof value !== 'object' || value === null || !('~standard' in value)) return false
  const props = value['~standard'] as Partial<StandardJSONSchemaV1.Props>
  return typeof props.jsonSchema?.output === 'function'
}

/** Converts a class's schema through Standard JSON Schema, refusing what it cannot represent. */
export function convertSchema(value: unknown, owner: SchemaOwner): JsonSchema {
  if (value === undefined) throw missingProperty(owner.cls, owner.property)
  if (!hasJsonSchema(value)) {
    throw invalidSchema(owner.cls, owner.property, 'it has no Standard JSON Schema interface')
  }
  try {
    const json = value['~standard'].jsonSchema.output({ target: 'draft-2020-12' })
    return Object.fromEntries(Object.entries(json).filter(([key]) => key !== '$schema'))
  } catch (error) {
    const reason = error instanceof Error ? error.message : 'the converter refused it'
    throw invalidSchema(owner.cls, owner.property, reason)
  }
}
