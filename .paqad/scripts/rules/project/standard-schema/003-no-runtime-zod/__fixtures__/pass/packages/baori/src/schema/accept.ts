import type { StandardSchemaV1 } from '@standard-schema/spec'

export function accepts(value: unknown): value is StandardSchemaV1 {
  if (typeof value !== 'object' || value === null) return false
  return '~standard' in value
}
