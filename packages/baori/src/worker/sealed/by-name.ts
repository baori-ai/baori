/** The value at a context path, or undefined where any part of it is missing. */
function valueAt(context: object, path: string): unknown {
  return path
    .split('.')
    .reduce<unknown>(
      (value, part) =>
        typeof value === 'object' && value !== null ? Reflect.get(value, part) : undefined,
      context,
    )
}

function fieldsOf(schema: unknown): readonly string[] {
  const properties: unknown =
    typeof schema === 'object' && schema !== null ? Reflect.get(schema, 'properties') : undefined
  return typeof properties === 'object' && properties !== null ? Object.keys(properties) : []
}

/**
 * Fills a schema's fields by name from the plan's reads: the read equal to the field or ending in
 * .field, as the compiler wired it. A field with no value is left out.
 */
export function fillByName(schema: unknown, reads: readonly string[], context: object): object {
  const filled = fieldsOf(schema).flatMap((field) => {
    const read = reads.find((path) => path === field || path.endsWith(`.${field}`))
    const value = read === undefined ? undefined : valueAt(context, read)
    return value === undefined ? [] : [[field, value] as const]
  })
  return Object.fromEntries(filled)
}
