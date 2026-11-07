import { entry } from 'baori'

import NightlyReport from '../app/support/agents/nightly-report/NightlyReport.js'
import OrderStatus from '../app/support/agents/order-status/OrderStatus.js'
import Refund from '../app/support/agents/refund/Refund.js'

entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min' }, () => {
  entry(['http:/refunds', 'mcp'], Refund)
})

entry.http('/order-status', OrderStatus).public()

entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam')
