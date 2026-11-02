export default class Refund extends Agent {
  flow() {
    return this
      .approval(LargeRefund).when((c) => c.order.total > 100).withinDays(2)
      .waitMinutes(10)
      .step(IssueRefund).tries(2)
  }
}
