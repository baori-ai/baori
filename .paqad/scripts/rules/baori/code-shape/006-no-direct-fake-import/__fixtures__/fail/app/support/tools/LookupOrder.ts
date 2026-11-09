import { Tool } from 'baori'

import { shop } from '../../fakes/shop.js'

/** Looks up an order by importing the fake directly. */
export class LookupOrder extends Tool {
  run(input: { id: string }) {
    return shop.order(input.id)
  }
}
