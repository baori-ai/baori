import { Tool } from 'baori'

import type {
  Shop,
} from '../../fakes/shop.js'

export type { Shop as OrderShop } from '../../fakes/shop.js'

/** Tracks an order, with a type import over several lines and a type re-export. */
export class TrackOrder extends Tool {
  static override readonly connection = 'shop'

  run(input: { id: string }) {
    return this.connection<Shop>('shop').order(input.id)
  }
}
