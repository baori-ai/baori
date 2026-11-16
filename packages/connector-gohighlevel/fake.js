export { events } from './events.js'

const location = 'exampleLocation01'
const at = '2026-01-05T09:00:00.000Z'

const contactOf = (id, fields) => ({
  id,
  locationId: location,
  source: 'public api',
  tags: [],
  dateAdded: at,
  dateUpdated: at,
  ...fields,
})

const contacts = [
  contactOf('exampleContact501', {
    firstName: 'Robin',
    lastName: 'Example',
    name: 'Robin Example',
    email: 'robin.example@example.com',
    phone: '+1 555 0100',
    companyName: 'Example Bakery',
    tags: ['lead'],
  }),
  contactOf('exampleContact502', {
    firstName: 'Sam',
    lastName: 'Sample',
    name: 'Sam Sample',
    email: 'sam.sample@example.com',
    companyName: 'Sample Studio',
  }),
]

const opportunities = [
  {
    id: 'exampleOpportunity801',
    name: 'Example Bakery ovens',
    monetaryValue: 1200,
    pipelineId: 'examplePipeline1',
    pipelineStageId: 'exampleStageNew',
    status: 'open',
    source: 'website',
    contactId: 'exampleContact501',
    locationId: location,
    createdAt: at,
    updatedAt: at,
  },
  {
    id: 'exampleOpportunity802',
    name: 'Sample Studio lights',
    monetaryValue: 300,
    pipelineId: 'examplePipeline1',
    pipelineStageId: 'exampleStageWon',
    status: 'won',
    source: 'referral',
    contactId: 'exampleContact502',
    locationId: location,
    createdAt: at,
    updatedAt: at,
  },
]

const ensure = (holds, message) => {
  if (!holds) throw new Error(message)
}

const found = (list, id, kind) => {
  const one = list.find((item) => item.id === id)
  ensure(one !== undefined, `400 Bad Request: no ${kind} with this id`)
  return one
}

const ownLocation = (id) =>
  ensure(id === location, '403 Forbidden: the token has no access to this location')

const without = (input, key) =>
  Object.fromEntries(Object.entries(input).filter(([name]) => name !== key))

const contactAt = (input = {}) => found(contacts, input.contactId, 'contact')

const words = (contact) =>
  [contact.firstName, contact.lastName, contact.email, contact.phone, contact.companyName]
    .join(' ')
    .toLowerCase()

function searchContacts(input = {}) {
  ownLocation(input.locationId)
  const query = String(input.query ?? '').toLowerCase()
  const all = contacts.filter((contact) => words(contact).includes(query))
  const limit = Math.min(Number(input.pageLimit ?? 20), 500)
  const start = (Number(input.page ?? 1) - 1) * limit
  return { contacts: all.slice(start, start + limit), total: all.length }
}

const withContact = (opportunity) => {
  const { id, name, companyName, email, phone, tags } = found(
    contacts,
    opportunity.contactId,
    'contact',
  )
  return { ...opportunity, contact: { id, name, companyName, email, phone, tags } }
}

const checks = {
  q: (one, value) => one.name.toLowerCase().includes(value.toLowerCase()),
  pipeline_id: (one, value) => one.pipelineId === value,
  pipeline_stage_id: (one, value) => one.pipelineStageId === value,
  contact_id: (one, value) => one.contactId === value,
  status: (one, value) => value === 'all' || one.status === value,
}

function searchOpportunities(input = {}) {
  ownLocation(input.location_id)
  const matched = opportunities.filter((one) =>
    Object.entries(checks).every(
      ([name, check]) => input[name] === undefined || check(one, String(input[name])),
    ),
  )
  const limit = Math.min(Number(input.limit ?? 20), 100)
  const page = Number(input.page ?? 1)
  const shown = matched.slice((page - 1) * limit, page * limit)
  const nextPage = page * limit < matched.length ? page + 1 : null
  const meta = {
    total: matched.length,
    currentPage: page,
    nextPage,
    prevPage: page > 1 ? page - 1 : null,
  }
  return { opportunities: shown.map(withContact), meta }
}

function createContact(input = {}) {
  ownLocation(input.locationId)
  const fields = without(input, 'locationId')
  return { contact: contactOf(`exampleContact${500 + contacts.length + 1}`, fields) }
}

export default {
  'get-contact': (input) => ({ contact: contactAt(input) }),
  'search-contacts': searchContacts,
  'create-contact': createContact,
  'update-contact': (input = {}) => {
    const fields = without(input, 'contactId')
    return { succeded: true, contact: { ...contactAt(input), ...fields, dateUpdated: at } }
  },
  'create-note': (input = {}) => {
    contactAt(input)
    const { contactId, body = '', title = '' } = input
    return { note: { id: 'exampleNote902', body, title, contactId, userId: '', dateAdded: at } }
  },
  'add-tags': (input = {}) => ({
    tags: [...new Set([...contactAt(input).tags, ...(input.tags ?? [])])],
  }),
  'get-opportunity': (input = {}) => ({
    opportunity: withContact(found(opportunities, input.id, 'opportunity')),
  }),
  'search-opportunities': searchOpportunities,
}
