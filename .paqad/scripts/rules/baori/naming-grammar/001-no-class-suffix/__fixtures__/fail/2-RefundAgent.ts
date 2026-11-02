export default class RefundAgent extends Agent {
  flow() { return this.step(ClassifyTicketStep) }
}
export class ClassifyTicketStep extends AiStep {}
