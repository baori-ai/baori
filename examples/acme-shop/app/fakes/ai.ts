import { AI } from 'baori/testing'

import { ClassifyTicket } from '../support/steps/ClassifyTicket.js'
import { DraftRefundReply } from '../support/steps/DraftRefundReply.js'
import { citation } from '../support/steps/TemplateReply.js'

AI.fake(ClassifyTicket, { type: 'refund' })

AI.fake(DraftRefundReply, ({ name, orderId, amount, policies }) => ({
  text: `Hi ${name}, order ${orderId} is refunded with ${String(amount)} EUR.${citation(policies)}`,
}))
