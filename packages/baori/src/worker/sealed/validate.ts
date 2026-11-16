import type { StandardSchemaV1 } from '@standard-schema/spec'

import type { Schema } from '../../steps/types.js'

/** A value checked by a class's schema: what the schema gives back, or why it refused. */
export type Checked =
  | { readonly valid: true; readonly value: unknown }
  | { readonly valid: false; readonly why: string }

/** The dotted field path of an issue, such as order.lines.0.sku, read from either segment form. */
function pathOf(issue: StandardSchemaV1.Issue): string {
  return (issue.path ?? [])
    .map((segment) => (typeof segment === 'object' ? segment.key : segment))
    .map(String)
    .join('.')
}

/** One issue as its field path and message, so the person sees which field was refused (RL-a8ff). */
function described(issue: StandardSchemaV1.Issue): string {
  const path = pathOf(issue)
  return path === '' ? issue.message : `${path}: ${issue.message}`
}

/** Validates by Standard Schema. With no schema there is nothing to hold the value to. */
export async function checked(schema: Schema | undefined, value: unknown): Promise<Checked> {
  if (schema === undefined) return { valid: true, value }
  const result = await schema['~standard'].validate(value)
  if (result.issues === undefined) return { valid: true, value: result.value }
  return { valid: false, why: result.issues.map(described).join('; ') }
}
