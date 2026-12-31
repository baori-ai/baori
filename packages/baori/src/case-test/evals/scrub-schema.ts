/**
 * Reads what an input schema says of one value: the parts that describe it, and those of what stands inside it. A part
 * that cannot be found is read as personal, so a value nobody can read a schema for is never kept.
 */
export type Json = Readonly<Record<string, unknown>>

export const isJson = (value: unknown): value is Json =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

export const isPrivate = (schema: Json): boolean =>
  schema.dataClass === 'personal' || schema.dataClass === 'secret'

const unknown: Json = { dataClass: 'personal' }

const listed = (list: unknown): unknown[] => (Array.isArray(list) ? list : [])

/** What a JSON pointer inside the schema points at. */
function pointed(ref: string, top: Json): unknown {
  if (!ref.startsWith('#')) return undefined
  let at: unknown = top
  for (const step of ref.split('/').slice(1)) {
    const name = decodeURIComponent(step).replaceAll('~1', '/').replaceAll('~0', '~')
    at = Array.isArray(at) ? (at as unknown[])[Number(name)] : isJson(at) ? at[name] : undefined
  }
  return at
}

/** The parts of a schema a value may be read against: itself, what it points at and its branches. */
export function readings(schema: unknown, top: Json, seen: readonly unknown[] = []): Json[] {
  if (!isJson(schema) || seen.includes(schema)) return []
  const trail = [...seen, schema]
  const { $ref: ref, anyOf, oneOf, allOf } = schema
  const target = typeof ref === 'string' ? pointed(ref, top) : undefined
  const lost = typeof ref === 'string' && target === undefined ? [unknown] : []
  const branches = [target, schema.then, schema.else, ...[anyOf, oneOf, allOf].flatMap(listed)]
  return [schema, ...lost, ...branches.flatMap((one) => readings(one, top, trail))]
}

/** What describes the item at a place of a list: its own place in a tuple, else what every other item is. */
export const itemReadings = (schemas: readonly Json[], at: number, top: Json): Json[] =>
  schemas.flatMap(({ prefixItems, items, additionalItems }) => {
    const places = Array.isArray(items) ? listed(items) : listed(prefixItems)
    const rest = Array.isArray(items) ? additionalItems : items
    return readings(at < places.length ? places[at] : rest, top)
  })

/** Whether a key fits a pattern; one that cannot be read fits, so its values are read against it. */
function fits(pattern: string, key: string): boolean {
  try {
    return new RegExp(pattern, 'u').test(key)
  } catch {
    return true
  }
}

const isNamed = ({ properties }: Json, key: string): boolean =>
  isJson(properties) && Object.hasOwn(properties, key)

/** What describes the value of a key: its own property, every pattern its name fits, else any other property. */
export const keyReadings = (schemas: readonly Json[], key: string, top: Json): Json[] =>
  schemas.flatMap((schema) => {
    const { properties, patternProperties, additionalProperties } = schema
    const own = isJson(properties) && isNamed(schema, key) ? [properties[key]] : []
    const patterns = isJson(patternProperties) ? Object.entries(patternProperties) : []
    const found = [...own, ...patterns.filter(([one]) => fits(one, key)).map(([, one]) => one)]
    return (found.length > 0 ? found : [additionalProperties]).flatMap((one) => readings(one, top))
  })

/** Whether a key is itself a value, such as the name of a person in a record of people, and may name somebody. */
export const isPrivateKey = (schemas: readonly Json[], key: string, top: Json): boolean =>
  !schemas.some((schema) => isNamed(schema, key)) &&
  [
    ...keyReadings(schemas, key, top),
    ...schemas.flatMap(({ propertyNames }) => readings(propertyNames, top)),
  ].some(isPrivate)

export const isNamedKey = (schemas: readonly Json[], key: string): boolean =>
  schemas.some((schema) => isNamed(schema, key))
