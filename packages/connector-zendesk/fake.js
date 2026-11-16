export { events } from './events.js'

const created = '2026-01-05T09:00:00Z'

const people = [
  { id: 501, name: 'An Example Customer', email: 'customer@example.com' },
  { id: 502, name: 'Another Example Customer', email: 'other@example.com' },
]

const tickets = [
  { id: 1, subject: 'Order arrived damaged', status: 'open', requester_id: 501, day: '05' },
  { id: 2, subject: 'Refund question', status: 'closed', requester_id: 502, day: '06' },
  { id: 3, subject: 'Where is my parcel', status: 'pending', requester_id: 501, day: '07' },
].map(({ day, ...ticket }) => ({
  ...ticket,
  description: `An example description of ticket ${ticket.id}.`,
  created_at: `2026-01-${day}T09:00:00Z`,
  updated_at: `2026-01-${day}T10:00:00Z`,
}))

const pageSize = 100

const commentsOf = (id) =>
  Array.from({ length: id === 1 ? 120 : 2 }, (_, at) => ({
    id: id * 1000 + at + 1,
    type: 'Comment',
    body: `Example comment ${at + 1} on ticket ${id}.`,
    public: at % 2 === 0,
    author_id: at % 2 === 0 ? 501 : 900,
    created_at: created,
  }))

function ticketOf(input = {}) {
  const found = tickets.find((ticket) => ticket.id === Number(input.ticket_id))
  if (found === undefined) throw new Error('RecordNotFound: the ticket is not found')
  return found
}

function page(input) {
  const all = commentsOf(ticketOf(input).id)
  const size = Math.min(Number(input?.['page[size]'] ?? pageSize), pageSize)
  const after = Number(input?.['page[after]'] ?? 0)
  const comments = all.slice(after, after + size)
  const more = after + size < all.length
  return { comments, meta: { has_more: more, after_cursor: more ? String(after + size) : null } }
}

const emailOf = (ticket) => people.find(({ id }) => id === ticket.requester_id).email

const wordsOf = (ticket) => `${ticket.subject} ${ticket.description}`.toLowerCase()

const checks = {
  status: (ticket, value) => ticket.status === value,
  requester: (ticket, value) => emailOf(ticket) === value,
  text: (ticket, value) =>
    value
      .toLowerCase()
      .split(' ')
      .every((word) => wordsOf(ticket).includes(word)),
  created_since: (ticket, value) => ticket.created_at >= value,
  updated_since: (ticket, value) => ticket.updated_at >= value,
}

const matches =
  (input = {}) =>
  (ticket) =>
    Object.entries(checks).every(
      ([name, check]) => input[name] === undefined || check(ticket, String(input[name])),
    )

function written(input, change) {
  const ticket = ticketOf(input)
  if (ticket.status === 'closed')
    throw new Error('RecordInvalid: a closed ticket cannot be updated')
  return { ticket: { ...ticket, ...change, updated_at: '2026-01-08T09:00:00Z' } }
}

export default {
  'get-ticket': (input) => {
    const ticket = ticketOf(input)
    return { ticket, users: people.filter(({ id }) => id === ticket.requester_id) }
  },
  'list-ticket-comments': page,
  'search-tickets': (input) => {
    const results = tickets
      .filter(matches(input))
      .sort((a, b) => (a.created_at < b.created_at ? 1 : -1))
    return { results, count: results.length, next_page: null, previous_page: null }
  },
  'add-comment': (input) => written(input, {}),
  'update-status': (input) => written(input, { status: input?.ticket?.status }),
}
