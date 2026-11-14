const deepest = 64

const isPlain = (value: object): boolean => {
  const proto: unknown = Object.getPrototypeOf(value)
  return proto === Object.prototype || proto === null
}

function scalarWhy(value: unknown): string | undefined {
  if (typeof value === 'number' && !Number.isFinite(value)) return `it holds ${String(value)}`
  const fits = ['string', 'boolean', 'number'].includes(typeof value)
  return fits ? undefined : `it holds a ${typeof value}`
}

function firstWhy(items: readonly unknown[], depth: number): string | undefined {
  for (const item of items) {
    const why = item === undefined ? undefined : notJson(item, depth + 1)
    if (why !== undefined) return why
  }
  return undefined
}

/** Why a value cannot cross between processes as JSON, or undefined when it can. */
export function notJson(value: unknown, depth = 0): string | undefined {
  if (depth > deepest) return `it nests deeper than ${String(deepest)} levels`
  if (value === null) return undefined
  if (typeof value !== 'object') return scalarWhy(value)
  if (Array.isArray(value)) {
    return value.includes(undefined) ? 'it holds undefined in a list' : firstWhy(value, depth)
  }
  if (!isPlain(value)) return `it holds a ${value.constructor.name} object`
  return firstWhy(Object.values(value), depth)
}
