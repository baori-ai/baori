import { entry } from 'baori'

import Ticket from '../app/support/agents/ticket/Ticket.js'

entry.http('/ticket', Ticket)
