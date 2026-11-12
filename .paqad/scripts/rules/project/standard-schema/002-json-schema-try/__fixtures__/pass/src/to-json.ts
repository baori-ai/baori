import type { StandardJSONSchemaV1 } from '@standard-schema/spec'
import { badSchema } from './errors.js'

export function toJson(schema: StandardJSONSchemaV1, owner: string): Record<string, unknown> {
  try {
    return schema['~standard'].jsonSchema.input({ target: 'draft-2020-12' })
  } catch (error) {
    throw badSchema(owner, error instanceof Error ? error.message : 'refused')
  }
}
