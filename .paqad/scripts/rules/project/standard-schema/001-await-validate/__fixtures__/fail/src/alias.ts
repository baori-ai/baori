import type { StandardSchemaV1 } from '@standard-schema/spec'

export function firstIssue(schema: StandardSchemaV1, input: unknown): string {
  const standard = schema['~standard']
  const outcome = standard.validate(input)
  if (outcome instanceof Promise) return 'pending'
  return outcome.issues?.[0]?.message ?? ''
}
