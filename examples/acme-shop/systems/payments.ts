import type { RefundOutcome } from '../schemas/refund-outcome.js'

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
   * Looks up by refund reference: run receives no operation id, so the reference stands in for it.
   * Do not copy this as the retry pattern; a real provider is asked by operation id.
   */
  find(id: string): RefundOutcome | undefined {
    return issued.find((outcome) => outcome.reference === id)
  },
}
