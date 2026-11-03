import { Agent } from 'baori'

export default class RefundAgent extends Agent {
  readonly name = 'refund'

  describe(): string {
    return 'Refunds an order'
  }
}
