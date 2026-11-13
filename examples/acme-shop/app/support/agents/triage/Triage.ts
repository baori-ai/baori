import { Agent, type AgentFlow } from 'baori'

import { Policies } from '../../knowledge/Policies.js'
import { CustomerNotes } from '../../memory/CustomerNotes.js'
import { SecondContact } from '../../notifications/SecondContact.js'
import { Ticket } from '../../schemas/Ticket.js'
import { TriageResult } from '../../schemas/TriageResult.js'
import { DraftTriageReply } from '../../steps/DraftTriageReply.js'
import { LookupOrder } from '../../tools/LookupOrder.js'

export default class Triage extends Agent {
  readonly title = 'Answer a customer mail from the shop policies'
  readonly input = Ticket
  readonly output = TriageResult

  flow(): AgentFlow {
    return this.recall(CustomerNotes)
      .about((c) => c.input.customerId)
      .search(Policies)
      .for((c) => c.input.body)
      .step(LookupOrder)
      .with((c) => ({ orderId: c.input.orderId }))
      .notify(SecondContact)
      .when((c) => c.customerNotes.contacts > 0)
      .stopUnless((c) => c.policies.length > 0)
      .orHandOver('support')
      .step(DraftTriageReply)
      .with((c) => ({
        orderId: c.order.id,
        status: c.order.status,
        contacts: c.customerNotes.contacts,
        policies: c.policies,
      }))
      .remember(CustomerNotes)
      .with((c) => ({ lastTopic: c.policies[0]?.document ?? 'question' }))
      .increment('contacts')
      .orContinue()
      .output((c) => ({ reply: c.reply, secondContact: c.customerNotes.contacts > 0 }))
  }
}
