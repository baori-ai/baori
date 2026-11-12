import type { StandardJSONSchemaV1 } from '@standard-schema/spec'

export function canConvert(value: StandardJSONSchemaV1): boolean {
  const props = value['~standard']
  return typeof props.jsonSchema.output === 'function'
}
