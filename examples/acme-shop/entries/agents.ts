import { entry } from 'baori'

import NightlyReport from '../app/support/agents/nightly-report/NightlyReport.js'
import OrderStatus from '../app/support/agents/order-status/OrderStatus.js'
import Refund from '../app/support/agents/refund/Refund.js'
import Triage from '../app/support/agents/triage/Triage.js'

entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min', burst: 120 }, () => {
  entry(['http:/refunds', 'mcp'], Refund)
  entry(['http:/triage'], Triage)
})

entry.webhook('zendesk', Refund).signedWith('zendesk')

entry.http('/order-status', OrderStatus).public()

entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam')
