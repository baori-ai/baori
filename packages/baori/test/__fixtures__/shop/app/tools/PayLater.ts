import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'
import { Payment } from './PayBack.js'

export class PayLater extends Tool {
  static override readonly connection = 'pay'
  override readonly access = 'write'
  override readonly unique = ['orderId']
  override readonly input = z.strictObject({ orderId: z.string(), amount: z.number() })
  override readonly output = Payment
}
