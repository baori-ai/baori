import { entry } from 'baori'

import Refund from '../app/agents/refund/Refund.js'

entry.group({ prefix: 'support', by: 'api-key:support' }, () => {
  entry(['http:/refunds', 'mcp'], Refund)
})
