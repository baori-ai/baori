const funnel = 'fnl_example01'

const contacts = [
  {
    id: 'cnt_example501',
    status: 'lead',
    email: 'robin.example@example.com',
    phone: '+1 555 0100',
    firstName: 'Robin',
    lastName: 'Example',
    name: 'Robin Example',
    website: 'https://bakery.example.com',
    birthday: '1990-06-15',
    address: {
      postalCode: '10115',
      city: 'Berlin',
      state: 'Berlin',
      country: 'DE',
      street: 'Example Street',
      houseNumber: '1',
    },
    meta: {
      ps_timezone: 'Europe/Berlin',
      ps_converted_at: '2026-01-05T09:00:00.000Z',
      ps_first_seen_at: '2026-01-05T08:58:00.000Z',
      ps_last_seen_at: '2026-01-05T09:00:00.000Z',
      ps_source: 'funnel',
      ps_start_slug: 'start',
      ps_end_slug: 'result',
      ps_email_verified: true,
      ps_embed: false,
    },
    utmParams: { utm_source: 'newsletter', utm_medium: 'email', utm_campaign: 'spring' },
    properties: { quiz_answer: 'Ovens', score: 42 },
  },
  {
    id: 'cnt_example502',
    status: 'lead',
    email: 'sam.sample@example.com',
    firstName: 'Sam',
    lastName: 'Sample',
    name: 'Sam Sample',
    meta: { ps_source: 'funnel', ps_email_verified: false, ps_embed: true },
    utmParams: {},
    properties: {},
  },
]

export const notice = {
  id: 'session-example-77',
  contactId: 'cnt_example501',
  funnelName: 'Bakery lead form',
  meta: { createdAt: '2026-01-05T08:58:00.000Z', completedAt: '2026-01-05T09:00:00.000Z' },
}

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

export default {
  'get-contact': (input = {}) => {
    ensure(input.funnelId === funnel, '404 Not Found: no funnel with this id for this key')
    const contact = contacts.find(({ id }) => id === input.contactId)
    ensure(contact !== undefined, '404 Not Found: no contact with this contactId in the funnel')
    return { data: contact }
  },
}
