import type { CallRoute, Fields, Settled } from './messages.js'

/** The most the guard reads of one answer. */
export const answerLimit: number = 16 * 1024 * 1024

const keysOf: Readonly<Record<CallRoute, readonly string[]>> = {
  '/map': ['input', 'reads', 'readsPartial'],
  '/condition': ['result'],
  '/execute': ['output', 'preview', 'source', 'parked'],
  '/fake': ['output', 'cost'],
  '/output': ['output'],
  '/reconcile': ['outcome', 'output'],
  '/check': ['ready', 'output'],
}

/** What goes back to the guard. No body means an empty one. */
export interface Shaped {
  readonly status: 200 | 500
  readonly body?: string
}

/** The call an answer belongs to. */
export interface Answered {
  readonly route: CallRoute
  readonly path: string
  readonly isWrite: boolean
}

const none: Shaped = { status: 500 }

/** A cut message stays under the limit even if JSON turns every byte kept into six. */
const keptOfACutMessage = Math.floor(answerLimit / 8)

function failure(message: string, retryable: boolean): Shaped {
  const body = JSON.stringify({ error: { message, retryable } })
  if (Buffer.byteLength(body) <= answerLimit) return { status: 200, body }
  const cut = Buffer.from(message).subarray(0, keptOfACutMessage).toString()
  const held = `${cut} (message cut to the 16 MiB the guard reads)`
  return { status: 200, body: JSON.stringify({ error: { message: held, retryable } }) }
}

function fieldsOf(route: CallRoute, fields: Fields): Fields {
  const kept = keysOf[route].filter((key) => fields[key] !== undefined)
  return Object.fromEntries(kept.map((key) => [key, fields[key]]))
}

/**
 * The answer as the guard reads it: exactly the fields of the route, or one whole failure, or an
 * empty 500. An answer over the guard's limit says so on a read. On a write it is no usable answer,
 * since the body ran and a stated failure would open the fallback.
 */
export function shapeAnswer(settled: Settled, call: Answered): Shaped {
  if (settled.kind === 'none') return none
  if (settled.kind === 'stated') return failure(settled.failure.message, settled.failure.retryable)
  const body = JSON.stringify(fieldsOf(call.route, settled.fields))
  if (Buffer.byteLength(body) <= answerLimit) return { status: 200, body }
  if (call.isWrite) return none
  return failure(
    `The answer of ${call.path} is over the 16 MiB the guard reads. Return less.`,
    false,
  )
}
