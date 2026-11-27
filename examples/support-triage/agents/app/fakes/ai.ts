import { AI } from 'baori/testing'

import { citation } from '../support/steps/citation.js'
import { DraftTriageReply } from '../support/steps/DraftTriageReply.js'

const again = 'Sorry you had to write again; the owner looks at it today. '

AI.fake(DraftTriageReply, ({ orderId, status, contacts, policies }) => ({
  text: `${contacts > 0 ? again : ''}Order ${orderId} is ${status}.${citation(policies)}`,
}))
