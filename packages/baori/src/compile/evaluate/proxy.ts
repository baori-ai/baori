import type { Evaluation } from './outcome.js'

const silent = new Set(['then', 'toJSON', 'valueOf', 'toString', 'constructor'])

/** The paths no other path goes further down from. */
export function leaves(paths: readonly string[]): string[] {
  return paths.filter((path) => !paths.some((other) => other.startsWith(`${path}.`)))
}

function primitive(): string {
  return ''
}

/** Runs a function against a recording context and returns the leaf paths it read. */
export function record(fn: (c: unknown) => unknown): Evaluation {
  const seen: string[] = []
  const known = new WeakMap<object, string>()
  const make = (path: string): object => {
    const proxy: object = new Proxy(primitive, {
      get(target, property) {
        if (property === Symbol.toPrimitive) return target
        if (typeof property === 'symbol' || silent.has(property)) return undefined
        const next = path === '' ? property : `${path}.${property}`
        if (!seen.includes(next)) seen.push(next)
        return make(next)
      },
      apply: () => make(path),
    })
    known.set(proxy, path)
    return proxy
  }
  const value = fn(make(''))
  const entries: [string, unknown][] =
    typeof value === 'object' && value !== null ? Object.entries(value) : []
  const fields: Record<string, string> = {}
  for (const [field, item] of entries) {
    const path = typeof item === 'function' ? known.get(item) : undefined
    if (path !== undefined) fields[field] = path
  }
  const keys = entries.map(([field]) => field)
  return { reads: leaves(seen), fields, keys, source: String(fn) }
}
