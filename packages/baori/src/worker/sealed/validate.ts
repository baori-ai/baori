import type { Schema } from '../../steps/types.js'

/** A value checked by a class's schema: what the schema gives back, or why it refused. */
export type Checked =
  | { readonly valid: true; readonly value: unknown }
  | { readonly valid: false; readonly why: string }

/** Validates by Standard Schema. With no schema there is nothing to hold the value to. */
export async function checked(schema: Schema | undefined, value: unknown): Promise<Checked> {
  if (schema === undefined) return { valid: true, value }
  const result = await schema['~standard'].validate(value)
  if (result.issues === undefined) return { valid: true, value: result.value }
  return { valid: false, why: result.issues.map((issue) => issue.message).join('; ') }
}
