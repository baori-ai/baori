import { Notification } from 'baori'

import type { Order } from '../../schemas/Order.js'

/** Tells the owner a customer wrote again about one order, so that ticket is looked at first. */
export class SecondContact extends Notification {
  readonly title = 'Put a returning customer first'

  message(c: { readonly order: Order }): string {
    return `Second time about the same order (${c.order.id})`
  }
}
