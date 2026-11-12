import type { StandardSchemaV1 } from '@standard-schema/spec'

export function peek(schema: StandardSchemaV1, input: unknown): boolean {
  const result = schema['~standard'].validate(input)
  return 'issues' in result && result.issues === undefined
}
