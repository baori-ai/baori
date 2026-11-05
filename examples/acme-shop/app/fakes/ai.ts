import { AI } from 'baori/testing'

import { ClassifyTicket } from '../support/steps/ClassifyTicket.js'
import { DraftRefundReply } from '../support/steps/DraftRefundReply.js'

AI.fake(ClassifyTicket, { type: 'refund' })

AI.fake(DraftRefundReply, ({ name, orderId, amount }) => ({
  text: `Hi ${name}, order ${orderId} is refunded with ${String(amount)} EUR.`,
}))
