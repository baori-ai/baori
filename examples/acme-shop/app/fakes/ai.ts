import { AI } from 'baori/testing'

import { ClassifyTicket } from '../support/steps/ClassifyTicket.js'
import { DraftRefundReply } from '../support/steps/DraftRefundReply.js'
import { DraftTriageReply } from '../support/steps/DraftTriageReply.js'
import { citation } from '../support/steps/citation.js'

AI.fake(ClassifyTicket, { type: 'refund' })

AI.fake(DraftRefundReply, ({ name, orderId, amount, policies }) => ({
  text: `Hi ${name}, order ${orderId} is refunded with ${String(amount)} EUR.${citation(policies)}`,
}))

AI.fake(DraftTriageReply, ({ orderId, status, contacts, policies }) => ({
  text: `${contacts > 0 ? 'Sorry you had to write again; the owner looks at it today. ' : ''}Order ${orderId} is ${status}.${citation(policies)}`,
}))
