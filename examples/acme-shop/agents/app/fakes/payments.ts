import type { RefundOutcome } from '../support/schemas/RefundOutcome.js'

const issued: RefundOutcome[] = []

/** The payments system, held by the fake host: records each refund it is asked for. */
export const payments = {
  refund(orderId: string, amount: number): Promise<RefundOutcome> {
    const outcome = { ok: true, amount, reference: `R-${orderId}-${String(issued.length + 1)}` }
    issued.push(outcome)
    return Promise.resolve(outcome)
  },
  queue(orderId: string, amount: number): Promise<RefundOutcome> {
    return Promise.resolve({ ok: true, amount, reference: `Q-${orderId}` })
  },
  /**
   * Finds a refund only when handed its reference, which stands in for the operation id here. A
   * real operation id finds nothing; do not copy this as the retry pattern.
   */
  find(id: string): Promise<RefundOutcome | undefined> {
    return Promise.resolve(issued.find((outcome) => outcome.reference === id))
  },
}

/** The payments system as a tool reaches it through this.connection(). */
export type Payments = typeof payments
