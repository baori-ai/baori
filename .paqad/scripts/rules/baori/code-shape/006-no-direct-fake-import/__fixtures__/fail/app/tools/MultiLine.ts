import { Tool } from 'baori'

import {
  shop,
  type Shop,
} from '../fakes/shop.js'

/** Looks up an order through a fake imported over several lines. */
export class MultiLine extends Tool {
  run(input: { id: string }): ReturnType<Shop['order']> {
    return shop.order(input.id)
  }
}
