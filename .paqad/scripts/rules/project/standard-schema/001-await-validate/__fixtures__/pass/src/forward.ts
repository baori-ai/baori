import type { StandardSchemaV1 } from '@standard-schema/spec'

export function forward(schema: StandardSchemaV1, input: unknown) {
  const props = schema['~standard']
  const note = "props.validate(input) is awaited by the caller"
  void note
  return props.validate(input)
}
