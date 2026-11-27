import { Notification } from 'baori'

import type { Order } from '../../schemas/Order.js'

interface Returning {
  readonly order: Order
}

export class SecondContact extends Notification {
  readonly title = 'Put a returning customer first'

  message(c: Returning): string {
    return `Second time about the same order (${c.order.id})`
  }
}
