/**
 * The small part of JSON Schema the tool shapes use: type, properties, required, additionalProperties, items, enum,
 * pattern, minLength, maxLength, minimum and maximum. It checks a tool's input and a recorded structuredContent with
 * no dependency, and gives the first field that does not fit.
 */

/** A schema in the subset above. */
export interface Shape {
  readonly type?: string
  readonly properties?: Readonly<Record<string, Shape>>
  readonly required?: readonly string[]
  readonly additionalProperties?: boolean
  readonly items?: Shape
  readonly enum?: readonly unknown[]
  readonly pattern?: string
  readonly minLength?: number
  readonly maxLength?: number
  readonly minimum?: number
  readonly maximum?: number
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const typeOf = (value: unknown): string => {
  if (Array.isArray(value)) return 'array'
  if (value === null) return 'null'
  if (Number.isInteger(value)) return 'integer'
  return typeof value
}

const fitsType = (type: string | undefined, value: unknown): boolean =>
  type === undefined || type === typeOf(value) || (type === 'number' && typeOf(value) === 'integer')

function textProblem(shape: Shape, value: string): string | undefined {
  if (shape.minLength !== undefined && value.length < shape.minLength) return 'is too short'
  if (shape.maxLength !== undefined && value.length > shape.maxLength) return 'is too long'
  if (shape.pattern !== undefined && !new RegExp(shape.pattern, 'u').test(value))
    return 'is not in the right form'
  return undefined
}

function numberProblem(shape: Shape, value: number): string | undefined {
  if (shape.minimum !== undefined && value < shape.minimum) return 'is too small'
  if (shape.maximum !== undefined && value > shape.maximum) return 'is too large'
  return undefined
}

function objectProblem(
  shape: Shape,
  value: Record<string, unknown>,
  at: string,
): string | undefined {
  for (const key of shape.required ?? []) if (!(key in value)) return `${at}${key} is missing`
  for (const [key, inner] of Object.entries(value)) {
    const rule = shape.properties?.[key]
    if (rule === undefined) {
      if (shape.additionalProperties === false) return `${at}${key} is not allowed`
      continue
    }
    const found = problemOf(rule, inner, `${at}${key}.`)
    if (found !== undefined) return found
  }
  return undefined
}

function arrayProblem(shape: Shape, value: readonly unknown[], at: string): string | undefined {
  if (shape.items === undefined) return undefined
  for (const [index, inner] of value.entries()) {
    const found = problemOf(shape.items, inner, `${at}${String(index)}.`)
    if (found !== undefined) return found
  }
  return undefined
}

function ownProblem(shape: Shape, value: unknown): string | undefined {
  if (!fitsType(shape.type, value)) return `must be a ${shape.type ?? 'value'}`
  if (shape.enum !== undefined && !shape.enum.includes(value))
    return 'is not one of the allowed values'
  if (typeof value === 'string') return textProblem(shape, value)
  if (typeof value === 'number') return numberProblem(shape, value)
  return undefined
}

/** The first problem of a value against a shape, as "field says what", or undefined when it fits. */
export function problemOf(shape: Shape, value: unknown, at = ''): string | undefined {
  const own = ownProblem(shape, value)
  if (own !== undefined) return `${at === '' ? 'the value ' : at.slice(0, -1) + ' '}${own}`
  if (isRecord(value)) return objectProblem(shape, value, at)
  if (Array.isArray(value)) return arrayProblem(shape, value, at)
  return undefined
}
