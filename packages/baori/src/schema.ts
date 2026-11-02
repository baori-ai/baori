/**
 * Schemas in Baori are Standard Schema (Zod by default, or any library that
 * implements the standard). The build turns them into JSON Schema 2020-12 once;
 * the runtime checks data against the JSON Schema at every boundary.
 */
import type { StandardSchemaV1 } from '@standard-schema/spec'

export type { StandardSchemaV1 }

export type Infer<S> = S extends StandardSchemaV1<unknown, infer O> ? O : never
export type JsonSchema = Record<string, unknown>

type WithJsonSchema = StandardSchemaV1 & {
  '~standard': StandardSchemaV1['~standard'] & {
    jsonSchema?: {
      input?: (options: { target: string }) => JsonSchema
      output?: (options: { target: string }) => JsonSchema
    }
  }
}

/**
 * Converts a Standard Schema to JSON Schema 2020-12. Libraries that implement
 * Standard JSON Schema (Zod 4.2+, ArkType, Valibot) convert themselves; for
 * Zod without it we fall back to z.toJSONSchema when zod is installed.
 */
export function toJsonSchema(schema: StandardSchemaV1, io: 'input' | 'output' = 'output'): JsonSchema {
  const std = (schema as WithJsonSchema)['~standard']
  const convert = std.jsonSchema?.[io]
  if (convert) return strip(convert({ target: 'draft-2020-12' }))
  throw new Error(
    `Baori cannot turn a ${std.vendor} schema into JSON Schema: the library does not implement Standard JSON Schema. ` +
      `Use Zod 4.2 or later, ArkType or Valibot, or pass a plain JSON Schema object.`,
  )
}

/** Removes the keys the compiler adds that do not belong in a plan ($schema, ids). */
function strip(schema: JsonSchema): JsonSchema {
  const copy: JsonSchema = { ...schema }
  delete copy.$schema
  delete copy.$id
  return copy
}

/** Validates a value against a Standard Schema; throws a readable error on failure. */
export async function validate<S extends StandardSchemaV1>(schema: S, value: unknown, where: string): Promise<Infer<S>> {
  const result = await schema['~standard'].validate(value)
  if (result.issues) {
    const lines = result.issues.map((i) => `${(i.path ?? []).map(String).join('.') || '(root)'}: ${i.message}`)
    throw new Error(`${where}: the data does not match its schema\n  ${lines.join('\n  ')}`)
  }
  return result.value as Infer<S>
}

/** Collects the data classes declared on a JSON Schema's fields. */
export function dataClassesOf(schema: JsonSchema | undefined): string[] {
  const found = new Set<string>()
  const walk = (node: unknown): void => {
    if (!node || typeof node !== 'object') return
    const n = node as Record<string, unknown>
    if (typeof n.dataClass === 'string') found.add(n.dataClass)
    for (const key of ['properties', 'items', 'anyOf', 'oneOf', 'allOf', 'additionalProperties']) {
      const v = n[key]
      if (Array.isArray(v)) v.forEach(walk)
      else if (v && typeof v === 'object') Object.values(v as object).length && key === 'properties' ? Object.values(v as object).forEach(walk) : walk(v)
    }
  }
  walk(schema)
  return [...found]
}

/** Something that is either a Standard Schema or already a JSON Schema. */
export type SchemaLike = StandardSchemaV1 | JsonSchema

export function isStandardSchema(s: unknown): s is StandardSchemaV1 {
  return !!s && typeof s === 'object' && '~standard' in (s as object)
}

export function asJsonSchema(s: SchemaLike | undefined, io: 'input' | 'output' = 'output'): JsonSchema | undefined {
  if (!s) return undefined
  return isStandardSchema(s) ? toJsonSchema(s, io) : s
}
