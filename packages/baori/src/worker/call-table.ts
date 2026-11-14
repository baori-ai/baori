import type { Fields, Settled, StatedFailure } from './messages.js'

const isObject = (value: unknown): value is Fields =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

function isStated(value: unknown): value is StatedFailure {
  return (
    isObject(value) && typeof value.message === 'string' && typeof value.retryable === 'boolean'
  )
}

function readReply(reply: Fields): Settled {
  const { answer, stated, noAnswer } = reply
  const given = [answer, stated, noAnswer].filter((part) => part !== undefined)
  if (given.length !== 1) return { kind: 'none' }
  if (isObject(answer)) return { kind: 'answer', fields: answer }
  if (isStated(stated)) return { kind: 'stated', failure: stated }
  return { kind: 'none' }
}

/**
 * The calls waiting on the child. Every message from the child is untrusted. A table made for one
 * call opens only its own id, once, so a child bound to that call can settle nothing else.
 */
export class CallTable {
  private next: number
  private closed = false
  private used = false
  private readonly once: boolean
  private readonly waiting = new Map<number, (settled: Settled) => void>()

  constructor(first = 1, once = false) {
    this.next = first
    this.once = once
  }

  /** Opens a call and gives its id with the promise of how it comes out. */
  open(): { readonly id: number; readonly settled: Promise<Settled> } {
    const id = this.next
    this.next += 1
    const spent = this.once && this.used
    this.used = true
    const settled = new Promise<Settled>((resolve) => {
      if (this.closed || spent) resolve({ kind: 'none' })
      else this.waiting.set(id, resolve)
    })
    return { id, settled }
  }

  /** Settles the call a message names. A message naming no call open is ignored. */
  settle(message: unknown): void {
    if (!isObject(message) || typeof message.id !== 'number') return
    const resolve = this.waiting.get(message.id)
    if (resolve === undefined) return
    this.waiting.delete(message.id)
    resolve(readReply(message))
  }

  /** Gives every call now and later no usable answer: the child is gone. */
  closeAll(): void {
    this.closed = true
    for (const resolve of this.waiting.values()) resolve({ kind: 'none' })
    this.waiting.clear()
  }
}
