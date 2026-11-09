import { Tool } from 'baori'

import { type Shop } from '../../fakes/shop.js'

/** Finds an order, with an inline type import. */
export class FindOrder extends Tool {
  static override readonly connection = 'shop'

  run(input: { id: string }) {
    return this.connection<Shop>('shop').order(input.id)
  }
}
