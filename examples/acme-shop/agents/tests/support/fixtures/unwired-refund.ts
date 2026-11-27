import { Agent, type AgentFlow, step } from 'baori'

import { FourEyes } from '../../../app/support/approvals/FourEyes.js'
import { LargeRefund } from '../../../app/support/approvals/LargeRefund.js'
import FraudCheck from '../../../app/support/agents/fraud-check/FraudCheck.js'
import { RefundResult } from '../../../app/support/schemas/RefundResult.js'
import { Ticket } from '../../../app/support/schemas/Ticket.js'
import { ClassifyTicket } from '../../../app/support/steps/ClassifyTicket.js'
import { DraftRefundReply } from '../../../app/support/steps/DraftRefundReply.js'
import { TemplateReply } from '../../../app/support/steps/TemplateReply.js'
import { IssueRefund } from '../../../app/support/tools/IssueRefund.js'
import { LookupCustomer } from '../../../app/support/tools/LookupCustomer.js'
import { LookupOrder } from '../../../app/support/tools/LookupOrder.js'
import { ManualRefund } from '../../../app/support/tools/ManualRefund.js'

/** The refund flow with the .with removed from the draft-reply line. */
export const UnwiredReply = class Refund extends Agent {
  readonly input = Ticket
  readonly output = RefundResult

  flow(): AgentFlow {
    return this.step(ClassifyTicket)
      .stopUnless((c) => c.type === 'refund')
      .parallel('lookups', [step(LookupOrder), step(LookupCustomer).optional()])
      .step(FraudCheck)
      .stopUnless((c) => c.fraud.ok)
      .approval(LargeRefund)
      .when((c) => c.order.total > 100)
      .approval(FourEyes)
      .when((c) => c.order.total > 1000)
      .waitMinutes(10)
      .step(IssueRefund)
      .orUse(ManualRefund)
      .with((c) => ({ orderId: c.order.id, amount: c.largeRefund.amount }))
      .step(DraftRefundReply)
      .orUse(TemplateReply)
      .title('Draft the reply, or use the template')
  }
}

/** The refund flow with the .with removed from the fraud-check line. */
export const UnwiredFraud = class Refund extends Agent {
  readonly input = Ticket
  readonly output = RefundResult

  flow(): AgentFlow {
    return this.step(ClassifyTicket)
      .parallel('lookups', [step(LookupCustomer)])
      .step(FraudCheck)
  }
}
