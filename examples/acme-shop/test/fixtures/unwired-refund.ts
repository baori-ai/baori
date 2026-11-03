import { Agent, type AgentFlow, step } from 'baori'

import { FourEyes } from '../../approvals/FourEyes.js'
import { LargeRefund } from '../../approvals/LargeRefund.js'
import FraudCheck from '../../agents/fraud-check/agent.js'
import { RefundResult } from '../../agents/refund/RefundResult.js'
import { Ticket } from '../../agents/refund/Ticket.js'
import { ClassifyTicket } from '../../steps/ClassifyTicket.js'
import { DraftRefundReply } from '../../steps/DraftRefundReply.js'
import { TemplateReply } from '../../steps/TemplateReply.js'
import { IssueRefund } from '../../tools/IssueRefund.js'
import { LookupCustomer } from '../../tools/LookupCustomer.js'
import { LookupOrder } from '../../tools/LookupOrder.js'
import { ManualRefund } from '../../tools/ManualRefund.js'

/** The refund flow with the .with removed from the draft-reply line. */
export const UnwiredReply = class Refund extends Agent {
  override readonly input = Ticket
  override readonly output = RefundResult

  override flow(): AgentFlow {
    return this.step(ClassifyTicket)
      .stopUnless((c) => c.type === 'refund')
      .parallel('lookups', [
        step(LookupOrder).with((c) => ({ id: c.input.orderId })),
        step(LookupCustomer)
          .optional()
          .with((c) => ({ id: c.input.customerId })),
      ])
      .step(FraudCheck)
      .with((c) => ({ customerId: c.customer?.id, amount: c.order.total }))
      .stopUnless((c) => c.fraud.ok)
      .approval(LargeRefund)
      .when((c) => c.order.total > 100)
      .approval(FourEyes)
      .when((c) => c.order.total > 1000)
      .waitMinutes(10)
      .as('coolOff')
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
  override readonly input = Ticket
  override readonly output = RefundResult

  override flow(): AgentFlow {
    return this.step(ClassifyTicket)
      .parallel('lookups', [step(LookupOrder)])
      .step(FraudCheck)
  }
}
