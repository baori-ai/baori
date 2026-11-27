import { defineBrain } from 'baori'

export const brain = defineBrain({
  kinds: {
    signup: {
      group: 'customers',
      states: ['new', 'paid', 'active'],
      match: ['email'],
      personal: ['email'],
      stuckDays: 7,
    },
    invoice: { group: 'money', states: ['open', 'paid'], stuckDays: 3 },
    article: { group: 'market', states: ['draft', 'published'], stuckDays: 14 },
    page: { group: 'offer', states: ['live'], stuckDays: 30 },
  },
  inputs: [
    { connection: 'stripe', events: ['customer.created', 'invoice.paid'], tool: 'stripe' },
    { connection: 'github', events: ['pull_request.merged'], tool: 'github' },
  ],
})
