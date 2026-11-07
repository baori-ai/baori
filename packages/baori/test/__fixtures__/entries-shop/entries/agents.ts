import { entry } from '../../../../src/index.js'
import Alpha from '../app/agents/alpha/Alpha.js'

entry.group({ prefix: 'shop', rateLimit: '60/min' }, () => {
  entry(['http', 'mcp'], Alpha)
})
