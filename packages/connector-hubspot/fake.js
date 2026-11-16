export { events } from './events.js'

const at = '2026-01-05T09:00:00.000Z'

const record = (id, properties) => ({
  id: String(id),
  properties,
  createdAt: at,
  updatedAt: at,
  archived: false,
})

const contacts = [
  record(501, {
    email: 'robin.example@example.com',
    firstname: 'Robin',
    lastname: 'Example',
    phone: '+1 555 0100',
    company: 'Example Bakery',
  }),
  record(502, {
    email: 'sam.sample@example.com',
    firstname: 'Sam',
    lastname: 'Sample',
    phone: '+1 555 0101',
    company: 'Sample Studio',
  }),
  record(503, { firstname: 'Kim', lastname: 'Example', company: 'Example Kiosk' }),
]

const pipelines = { default: ['appointmentscheduled', 'qualifiedtobuy', 'closedwon', 'closedlost'] }

const deals = [
  record(801, {
    dealname: 'Example Bakery ovens',
    amount: '1200',
    pipeline: 'default',
    dealstage: 'appointmentscheduled',
    closedate: '2026-02-01T00:00:00.000Z',
  }),
  record(802, {
    dealname: 'Sample Studio lights',
    amount: '300',
    pipeline: 'default',
    dealstage: 'qualifiedtobuy',
    closedate: '2026-03-01T00:00:00.000Z',
  }),
]

const notes = [
  {
    contact: '501',
    note: record(901, { hs_note_body: 'Asked for a price list.', hs_timestamp: at }),
  },
]

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const found = (list, key, kind) => {
  const one = list.find(key)
  ensure(one !== undefined, `404 OBJECT_NOT_FOUND: no ${kind} with this id`)
  return one
}

const contactOf = (input = {}) =>
  input.idProperty === 'email' && String(input.contactId).includes('@')
    ? found(contacts, (one) => one.properties.email === input.contactId, 'contact')
    : found(contacts, (one) => one.id === String(input.contactId), 'contact')

const dealOf = (input = {}) => found(deals, (one) => one.id === String(input.dealId), 'deal')

const valueOf = (input) => String(input?.filterGroups?.[0]?.filters?.[0]?.value ?? '')

function page(all, input = {}) {
  const limit = Math.min(Number(input.limit ?? 10), 200)
  const after = Number(input.after ?? 0)
  const results = all.slice(after, after + limit)
  const next = { next: { after: String(after + limit) } }
  return { total: all.length, results, ...(after + limit < all.length && { paging: next }) }
}

const changed = (one, properties) => record(one.id, { ...one.properties, ...properties })

const staged = Object.entries(pipelines).flatMap(([id, stages]) =>
  stages.map((stage) => `${id}/${stage}`),
)

function stagedDeal(input = {}) {
  const deal = dealOf(input)
  const after = { ...deal.properties, ...input.properties }
  const named = staged.includes(`${after.pipeline}/${after.dealstage}`)
  ensure(named, '400 VALIDATION_ERROR: pipeline and dealstage take internal ids, not labels')
  return changed(deal, input.properties)
}

const targets = { 202: [contacts, 'contact'], 214: [deals, 'deal'] }

function note(input = {}) {
  const [association = {}] = input.associations ?? []
  const [list, kind] = targets[association.types?.[0]?.associationTypeId ?? 202]
  found(list, (one) => one.id === String(association.to?.id), kind)
  return record(900 + notes.length + 1, { ...input.properties })
}

export default {
  'get-contact': contactOf,
  'search-contacts': (input) =>
    page(
      contacts.filter((one) => one.properties.email === valueOf(input)),
      input,
    ),
  'create-contact': (input) => record(500 + contacts.length + 1, { ...input?.properties }),
  'update-contact': (input) => changed(contactOf(input), input?.properties),
  'get-deal': dealOf,
  'search-deals': (input) => {
    const words = valueOf(input).toLowerCase().split(' ')
    const named = (one) =>
      words.every((word) => one.properties.dealname.toLowerCase().includes(word))
    return page(deals.filter(named), input)
  },
  'update-deal': stagedDeal,
  'create-note': note,
  'search-notes': (input) =>
    page(
      notes.filter((one) => one.contact === valueOf(input)).map(({ note: one }) => one),
      input,
    ),
}
