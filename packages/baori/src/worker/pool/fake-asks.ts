import type { AskMessage, Fields, Settled, ToldMessage } from '../messages.js'
import { connectionRoute } from '../messages.js'
import type { SealedChild } from '../sealed-child.js'

const isObject = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** The ask a tool's process sent, read strictly: anything else is not an ask. */
function askOf(message: unknown): AskMessage['ask'] | undefined {
  if (!isObject(message) || !isObject(message.ask)) return undefined
  const { seq, connection, member, args } = message.ask
  const fits =
    typeof seq === 'number' &&
    typeof connection === 'string' &&
    typeof member === 'string' &&
    Array.isArray(args)
  return fits ? { seq, connection, member, args } : undefined
}

function toldOf(seq: number, settled: Settled): ToldMessage {
  if (settled.kind === 'answer') return { told: { seq, value: settled.fields.value } }
  if (settled.kind === 'stated') return { told: { seq, failure: settled.failure.message } }
  return { told: { seq, failure: 'The fake host gave no answer, so the fake was not reached.' } }
}

/**
 * Passes each ask of a tool's process to the fake host and tells that process alone the answer.
 * The process asks only by connection, member and JSON arguments, the same as through its proxy.
 */
export function fakeAsks(host: Pick<SealedChild, 'call'>) {
  return (message: unknown, reply: (told: unknown) => void): boolean => {
    if (!isObject(message) || !('ask' in message)) return false
    const ask = askOf(message)
    if (ask === undefined) return true
    const { seq, connection, member, args } = ask
    void host.call(connectionRoute, { connection, member, args }).then((settled) => {
      reply(toldOf(seq, settled))
    })
    return true
  }
}
