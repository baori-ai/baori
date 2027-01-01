import { entry } from 'baori'

import FollowUp from '../app/sales/agents/follow-up/FollowUp.js'

entry(['http:/leads'], FollowUp)

entry.webhook('hubspot-leads', FollowUp).signedWith('hubspot').on('contact.creation')
