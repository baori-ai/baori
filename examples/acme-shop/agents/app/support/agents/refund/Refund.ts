import { Agent, type AgentFlow, step } from 'baori'

import { FourEyes } from '../../approvals/FourEyes.js'
import { LargeRefund } from '../../approvals/LargeRefund.js'
import { RefundIssued } from '../../notifications/RefundIssued.js'
import { SecondContact } from '../../notifications/SecondContact.js'
import { ClassifyTicket } from '../../steps/ClassifyTicket.js'
import { DraftRefundReply } from '../../steps/DraftRefundReply.js'
import { TemplateReply } from '../../steps/TemplateReply.js'
import { IssueRefund } from '../../tools/IssueRefund.js'
import { LookupCustomer } from '../../tools/LookupCustomer.js'
import { LookupOrder } from '../../tools/LookupOrder.js'
import { ManualRefund } from '../../tools/ManualRefund.js'
import FraudCheck from '../fraud-check/FraudCheck.js'
import { Policies } from '../../knowledge/Policies.js'
import { CustomerNotes } from '../../memory/CustomerNotes.js'
import { RefundResult } from '../../schemas/RefundResult.js'
import { Ticket } from '../../schemas/Ticket.js'
import { replyFacts } from './reply-facts.js'

export default class Refund extends Agent {
  readonly input = Ticket
  readonly output = RefundResult

  flow(): AgentFlow {
    return this.recall(CustomerNotes)
      .about((c) => c.input.customerId)
      .search(Policies)
      .for((c) => c.input.body)
      .step(ClassifyTicket)
      .stopUnless((c) => c.type === 'refund')
      .orHandOver('support')
      .parallel('lookups', [step(LookupOrder), step(LookupCustomer).optional()])
      .step(FraudCheck)
      .stopUnless((c) => c.fraud.ok)
      .orHandOver('fraud-team')
      .approval(LargeRefund)
      .when((c) => c.order.total > 100)
      .withinDays(2)
      .approval(FourEyes)
      .when((c) => c.order.total > 1000)
      .withinDays(2)
      .waitMinutes(10)
      .step(IssueRefund)
      .tries(2)
      .orUse(ManualRefund)
      .with((c) => ({ orderId: c.order.id, amount: c.largeRefund.amount }))
      .step(DraftRefundReply)
      .orUse(TemplateReply)
      .with(replyFacts)
      .remember(CustomerNotes)
      .with((c) => ({ lastTopic: c.type }))
      .increment('contacts')
      .orContinue()
      .notify(SecondContact)
      .when((c) => c.customerNotes.contacts > 0)
      .notify(RefundIssued)
      .output((c) => ({ refunded: c.refund.ok, amount: c.refund.amount, reply: c.reply }))
      .onFailed()
      .alert('#support-ai')
  }
}
