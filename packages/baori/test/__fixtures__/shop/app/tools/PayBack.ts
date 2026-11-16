import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export const Payment = z.object({ ok: z.boolean(), amount: z.number() })

export class PayBack extends Tool {
  static override readonly connection = 'pay'
  override readonly key = 'payment'
  override readonly access = 'write'
  override readonly input = z.strictObject({ orderId: z.string(), amount: z.number() })
  override readonly output = Payment

  override reconcile(): boolean {
    return true
  }
}
