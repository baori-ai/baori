import { entry } from 'baori'

import FollowUp from '../app/sales/agents/follow-up/FollowUp.js'
import LeadList from '../app/sales/agents/lead-list/LeadList.js'

entry(['http:/leads'], FollowUp)

entry.webhook('hubspot-leads', FollowUp).signedWith('hubspot').on('contact.creation')

entry(['http:/lead-list'], LeadList)
