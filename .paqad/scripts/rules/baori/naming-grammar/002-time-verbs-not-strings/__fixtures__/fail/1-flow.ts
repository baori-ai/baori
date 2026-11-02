export default class Refund extends Agent {
  flow() {
    return this
      .approval(LargeRefund).when((c) => c.order.total > 100).within('2d')
      .step(IssueRefund).tries(2)
  }
}
