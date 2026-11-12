import type { StandardJSONSchemaV1 } from '@standard-schema/spec'

export function inputOf(schema: StandardJSONSchemaV1): Record<string, unknown> {
  try {
    return schema['~standard'].jsonSchema.input({ target: 'draft-2020-12' })
  } catch {
    return {}
  }
}
