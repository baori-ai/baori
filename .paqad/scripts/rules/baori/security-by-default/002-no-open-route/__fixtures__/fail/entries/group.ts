import { entry } from 'baori'

import Status from '../app/agents/status/Status.js'

entry.group({ by: 'none' }, () => {
  entry.mcp(Status)
})
