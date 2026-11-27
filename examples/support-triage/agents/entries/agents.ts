import { entry } from 'baori'

import Triage from '../app/support/agents/triage/Triage.js'

entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min', burst: 120 }, () => {
  entry(['http:/triage'], Triage)
})

entry.webhook('zendesk', Triage).signedWith('zendesk')
