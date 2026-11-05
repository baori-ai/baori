import { Agent } from 'baori'

export default class Refund extends Agent {
  readonly name = 'refund'

  describe(): string {
    return 'Refunds an order'
  }
}
