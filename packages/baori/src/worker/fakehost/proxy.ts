import type { AskMessage, Fields, ToldMessage } from '../messages.js'
import { notJson } from './json-value.js'

/** The line from a tool's process to the fake host, through the front. */
export interface FakeLine {
  readonly ask: (connection: string, member: string, args: readonly unknown[]) => Promise<unknown>
  /** Takes a message the front told back; true when it was one. */
  readonly hear: (message: unknown) => boolean
}

const isObject = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

interface Waiting {
  readonly resolve: (value: unknown) => void
  readonly reject: (error: Error) => void
}

/** Opens the line on the process's channel. Each ask waits for the answer to its own number. */
export function fakeLine(send: (message: unknown) => void): FakeLine {
  let seq = 0
  const waiting = new Map<number, Waiting>()
  return {
    ask: (connection, member, args) => {
      const why = notJson(args)
      if (why !== undefined) {
        const said = `The fake ${connection}.${member} was given arguments that are not JSON: ${why}. Pass plain data.`
        return Promise.reject(new Error(said))
      }
      seq += 1
      const asked = seq
      const answered = new Promise<unknown>((resolve, reject) => {
        waiting.set(asked, { resolve, reject })
      })
      send({ ask: { seq: asked, connection, member, args } } satisfies AskMessage)
      return answered
    },
    hear: (message) => {
      if (!isObject(message) || !isObject(message.told)) return false
      const { seq: answered, value, failure } = message.told as ToldMessage['told']
      const waiter = waiting.get(answered)
      waiting.delete(answered)
      if (typeof failure === 'string') waiter?.reject(new Error(failure))
      else waiter?.resolve(value)
      return true
    },
  }
}

const unproxied = new Set(['then', 'toJSON', 'constructor'])

/**
 * The client a tool gets for a fake connection: every member the fake has as a function becomes an
 * async member the fake host answers, with JSON arguments and a JSON result.
 */
export function proxyOf(connection: string, fake: unknown, line: FakeLine): object {
  return new Proxy(Object.create(null) as object, {
    get: (_, member) => {
      if (typeof member !== 'string' || unproxied.has(member)) return undefined
      const found: unknown =
        typeof fake === 'object' && fake !== null ? Reflect.get(fake, member) : undefined
      if (typeof found !== 'function') return undefined
      return (...args: unknown[]) => line.ask(connection, member, args)
    },
  })
}

/** Every loaded fake as its proxy, by connection name. */
export function proxiesOf(
  fakes: ReadonlyMap<string, unknown>,
  line: FakeLine,
): Map<string, unknown> {
  return new Map([...fakes].map(([name, fake]) => [name, proxyOf(name, fake, line)]))
}
