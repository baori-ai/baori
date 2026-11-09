import { Tool } from 'baori'

import type { Shop } from '../../fakes/shop.js'

/** Looks up an order through the shop connection. */
export class LookupOrder extends Tool {
  static override readonly connection = 'shop'

  run(input: { id: string }) {
    return this.connection<Shop>('shop').order(input.id)
  }
}
