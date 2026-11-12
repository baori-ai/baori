import type { StandardJSONSchemaV1 } from '@standard-schema/spec'

export function outputOf(schema: StandardJSONSchemaV1): Record<string, unknown> {
  const json = schema['~standard'].jsonSchema.output({ target: 'draft-2020-12' })
  return { ...json }
}
