import type { RefundOutcome } from '../support/schemas/RefundOutcome.js'

const issued: RefundOutcome[] = []

/** The payments system, in process: records each refund it is asked for. */
export const payments = {
  refund(orderId: string, amount: number): RefundOutcome {
    const outcome = { ok: true, amount, reference: `R-${orderId}-${String(issued.length + 1)}` }
    issued.push(outcome)
    return outcome
  },
  queue(orderId: string, amount: number): RefundOutcome {
    return { ok: true, amount, reference: `Q-${orderId}` }
  },
  /**
   * Finds a refund only when handed its reference, which stands in for the operation id here. A
   * real operation id finds nothing; do not copy this as the retry pattern.
   */
  find(id: string): RefundOutcome | undefined {
    return issued.find((outcome) => outcome.reference === id)
  },
}

/** The payments system as a tool reaches it through this.connection(). */
export type Payments = typeof payments
