import { Agent, type AgentFlow, type In, step } from 'baori'

import { FourEyes } from '../../approvals/FourEyes.js'
import { LargeRefund } from '../../approvals/LargeRefund.js'
import { RefundIssued } from '../../notifications/RefundIssued.js'
import { ClassifyTicket } from '../../steps/ClassifyTicket.js'
import { DraftRefundReply } from '../../steps/DraftRefundReply.js'
import { TemplateReply } from '../../steps/TemplateReply.js'
import { IssueRefund } from '../../tools/IssueRefund.js'
import { LookupCustomer } from '../../tools/LookupCustomer.js'
import { LookupOrder } from '../../tools/LookupOrder.js'
import { ManualRefund } from '../../tools/ManualRefund.js'
import FraudCheck from '../fraud-check/agent.js'
import { RefundResult } from './RefundResult.js'
import { Ticket } from './Ticket.js'

/** What the lookups read: the ticket. */
interface Begin {
  readonly input: In<{ readonly input: typeof Ticket }>
}

const lookups = [
  step(LookupOrder).with((c: Begin) => ({ id: c.input.orderId })),
  step(LookupCustomer)
    .optional()
    .with((c: Begin) => ({ id: c.input.customerId })),
] as const

export default class Refund extends Agent {
  override readonly input = Ticket
  override readonly output = RefundResult

  override flow(): AgentFlow {
    return this.step(ClassifyTicket)
      .stopUnless((c) => c.type === 'refund')
      .orHandOver('support')
      .title('Stop unless the type is refund')
      .parallel('lookups', lookups)
      .title('Look up the order and the customer')
      .step(FraudCheck)
      .with((c) => ({ customerId: c.customer?.id, amount: c.order.total }))
      .stopUnless((c) => c.fraud.ok)
      .orHandOver('fraud-team')
      .title('Stop unless it looks clean')
      .approval(LargeRefund)
      .when((c) => c.order.total > 100)
      .withinDays(2)
      .title('Over 100 EUR: the support lead approves, within 2 days')
      .approval(FourEyes)
      .when((c) => c.order.total > 1000)
      .withinDays(2)
      .title('Over 1000 EUR: two people approve, within 2 days')
      .waitMinutes(10)
      .as('coolOff')
      .step(IssueRefund)
      .tries(2)
      .orUse(ManualRefund)
      .with((c) => ({ orderId: c.order.id, amount: c.largeRefund.amount }))
      .title('Issue the refund, two tries, or fall back to a manual refund')
      .step(DraftRefundReply)
      .orUse(TemplateReply)
      .with((c) => ({ name: c.customer?.name, orderId: c.order.id, amount: c.refund.amount }))
      .title('Draft the reply, or use the template')
      .notify(RefundIssued)
      .as('tellTeam')
      .output((c) => ({ refunded: c.refund.ok, amount: c.refund.amount, reply: c.reply }))
      .onFailed()
      .alert('#support-ai')
  }
}
