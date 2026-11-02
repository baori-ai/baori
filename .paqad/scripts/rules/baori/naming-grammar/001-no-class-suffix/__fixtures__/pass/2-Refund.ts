export default class Refund extends Agent {
  flow() { return this.step(ClassifyTicket) }
}
export class RefundIssued extends Notification {}
