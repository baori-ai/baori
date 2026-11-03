import { BuildError } from '../../errors/BuildError.js'
import type { Problem } from './outcome.js'
import { sealFilesystem } from './seal-fs.js'

/** What Node itself reads from the environment when a mapping starts a process. */
const internal = new Set<string | symbol>(['NODE_V8_COVERAGE'])

const signal = (problem: Problem): BuildError => new BuildError('impure-mapping', problem)

function thrower(problem: Problem): () => never {
  return () => {
    throw signal(problem)
  }
}

function swap(target: object, key: string, value: unknown): () => void {
  const saved = Object.getOwnPropertyDescriptor(target, key)
  Object.defineProperty(target, key, { value, configurable: true, writable: true })
  return () => {
    if (saved === undefined) Reflect.deleteProperty(target, key)
    else Object.defineProperty(target, key, saved)
  }
}

function sealedDate(date: DateConstructor): DateConstructor {
  return new Proxy(date, {
    apply: () => {
      throw signal('clock')
    },
    construct: (target, args: unknown[]) => {
      if (args.length === 0) throw signal('clock')
      return Reflect.construct(target, args) as object
    },
    get: (target, property) => {
      const value: unknown = property === 'now' ? thrower('clock') : Reflect.get(target, property)
      return value
    },
  })
}

const sealedEnv = new Proxy(
  {},
  {
    get: (target, name) => (internal.has(name) ? undefined : thrower('environment')()),
    ownKeys: () => [],
  },
)

/** Replaces the clock, random numbers and the environment with throwers; returns the undo. */
export function sealGlobals(): () => void {
  const undo = [
    swap(globalThis, 'Date', sealedDate(Date)),
    swap(Math, 'random', thrower('random')),
    swap(crypto, 'randomUUID', thrower('random')),
    swap(performance, 'now', thrower('clock')),
    swap(process, 'hrtime', Object.assign(thrower('clock'), { bigint: thrower('clock') })),
    swap(process, 'uptime', thrower('clock')),
    swap(crypto, 'getRandomValues', thrower('random')),
    sealFilesystem(thrower('filesystem')),
    swap(process, 'env', sealedEnv),
  ]
  return () => {
    for (const restore of undo.reverse()) restore()
  }
}

/** The problem an error stands for. */
export function problemOf(error: unknown): Problem {
  if (error instanceof BuildError && error.code === 'impure-mapping') {
    return error.message as Problem
  }
  const code = typeof error === 'object' && error !== null && 'code' in error ? error.code : ''
  return code === 'ERR_ACCESS_DENIED' ? 'denied' : 'throws'
}
