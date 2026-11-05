import { leaves } from '../../compile/evaluate/proxy.js'
import { sealGlobals } from '../../compile/evaluate/purity.js'

/** What a pure function came to on the real context: a plain copy, and what it read. */
export interface Reading {
  readonly value: unknown
  readonly reads: readonly string[]
  readonly partial: boolean
}

const silent = new Set(['then', 'toJSON', 'valueOf', 'toString', 'constructor'])
const isIndex = (name: string): boolean => /^\d+$/.test(name)
const isObject = (value: unknown): value is object => typeof value === 'object' && value !== null

function isDataField(object: object, name: string | symbol, value: unknown): name is string {
  if (typeof name === 'symbol' || silent.has(name) || typeof value === 'function') return false
  return !Array.isArray(object) || isIndex(name)
}

/** A recorder over real values: it hands out each value and writes down what was read. */
class Recorder {
  readonly seen: string[] = []
  partial = false
  private readonly targets = new WeakMap<object, object>()

  wrap<T extends object>(target: T, path: string): T {
    const proxy = new Proxy(target, {
      get: (object, name, receiver) => this.read(object, [name, path], receiver),
      ownKeys: (object) => {
        this.partial = true
        return Reflect.ownKeys(object)
      },
      has: (object, name) => {
        this.partial = true
        return Reflect.has(object, name)
      },
      set: () => false,
      deleteProperty: () => false,
      defineProperty: () => false,
    })
    this.targets.set(proxy, target)
    return proxy
  }

  private read(
    object: object,
    [name, path]: [string | symbol, string],
    receiver: unknown,
  ): unknown {
    const value: unknown = Reflect.get(object, name, receiver)
    if (!isDataField(object, name, value)) {
      this.partial ||= typeof name === 'symbol' || Array.isArray(object)
      return value
    }
    const next = path === '' ? name : `${path}.${name}`
    if (!this.seen.includes(next)) this.seen.push(next)
    return isObject(value) ? this.wrap(value, next) : value
  }

  /** A plain copy of what the function returned; an object handed out whole makes the reads partial. */
  unwrap(value: unknown): unknown {
    if (!isObject(value)) return value
    const target = this.targets.get(value)
    if (target !== undefined) {
      this.partial = true
      return target
    }
    if (Array.isArray(value)) return value.map((item) => this.unwrap(item))
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [key, this.unwrap(item)] as const),
    )
  }
}

const plainCopy = (value: unknown): unknown =>
  value === undefined ? undefined : (JSON.parse(JSON.stringify(value)) as unknown)

/**
 * Runs a mapping, condition, show or message on the real context with the clock, random numbers, the
 * environment and the filesystem sealed, as at build. It runs to its end in one go, so no tool body
 * sees the seal.
 */
export function readOver(fn: (c: never) => unknown, context: object): Reading {
  const recorder = new Recorder()
  const restore = sealGlobals()
  try {
    const value = fn(recorder.wrap(context, '') as never)
    const copied = plainCopy(recorder.unwrap(value))
    return { value: copied, reads: leaves(recorder.seen), partial: recorder.partial }
  } finally {
    restore()
  }
}

/** The raw value a condition returned, before any copy, so anything but a boolean is seen as it is. */
export function conditionOver(fn: (c: never) => unknown, context: object): unknown {
  const recorder = new Recorder()
  const restore = sealGlobals()
  try {
    return fn(recorder.wrap(context, '') as never)
  } finally {
    restore()
  }
}
