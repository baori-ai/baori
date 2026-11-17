const who = (address) => ({ emailAddress: { name: address.split('@')[0], address } })

const mail = (line) => {
  const [id, from, to, subject, day, text] = line.split('|')
  return {
    id,
    conversationId: `c${id}`,
    subject,
    from: who(from),
    toRecipients: [who(to)],
    ccRecipients: [],
    receivedDateTime: `${day}T09:00:00Z`,
    isRead: false,
    body: { contentType: 'text', content: text },
  }
}

const mailboxes = new Map(
  Object.entries({
    ann: [
      mail('ann2|robin@example.com|ann@example.com|Lunch|2026-11-09|Lunch on Friday?'),
      mail('ann1|supplier@example.com|ann@example.com|Invoice|2026-11-02|The invoice is attached.'),
    ],
    bob: [mail('bob1|stock@example.com|bob@example.com|Count|2026-11-10|Count on Monday.')],
    undefined: [mail('sample1|sender@example.com|person@example.com|Sample|2026-01-01|A sample.')],
  }),
)

const event = ([id, subject, start, end]) => ({
  id,
  subject,
  bodyPreview: '',
  start: { dateTime: start, timeZone: 'UTC' },
  end: { dateTime: end, timeZone: 'UTC' },
  isCancelled: false,
  webLink: `https://outlook.office365.com/calendar/item/${id}`,
  attendees: [],
})

const calendars = new Map(
  Object.entries({
    ann: [event(['ann1event', 'Ann: supplier call', '2026-11-16T09:00:00', '2026-11-16T10:00:00'])],
    bob: [
      event(['bob1event', 'Bob: stock count', '2026-11-16T10:00:00', '2026-11-16T11:00:00']),
      event(['bob2event', 'Bob: returns review', '2026-11-17T14:00:00', '2026-11-17T15:00:00']),
    ],
    undefined: [],
  }),
)

const copy = (value) => JSON.parse(JSON.stringify(value))

const outbox = new Map()
let made = 0

const own = (books, signedIn) => {
  const key = String(Object(signedIn).person)
  if (!books.has(key)) books.set(key, [])
  return books.get(key)
}

const missing = () => {
  throw new Error('404 ErrorItemNotFound: The specified object was not found in the store.')
}

const day = (stamp) => stamp.slice(0, 10)

const mailFilters = {
  from: (message, value) => message.from.emailAddress.address === value,
  subject: (message, value) => message.subject.toLowerCase().includes(value.toLowerCase()),
  after: (message, value) => day(message.receivedDateTime) > value,
  before: (message, value) => day(message.receivedDateTime) < value,
}

const plain = (stamp) => String(stamp).replace(/(Z|[+-]\d{2}:\d{2})$/u, '')

const kept = (list, filters, input) =>
  list.filter((one) =>
    Object.entries(filters)
      .map(([name, test]) => input[name] === undefined || test(one, input[name]))
      .every(Boolean),
  )

const page = (list) => list.slice(0, 10)

const listed = ({ id, conversationId, subject, from, receivedDateTime, isRead, body }) => ({
  id,
  conversationId,
  subject,
  from,
  receivedDateTime,
  isRead,
  bodyPreview: body.content.slice(0, 255),
})

const madeOf = (input) => {
  if (input.start?.dateTime === undefined || input.end?.dateTime === undefined) {
    throw new Error('400 ErrorInvalidRequest: Your request cannot be completed.')
  }
  made += 1
  return {
    id: `fake${String(made)}event`,
    subject: input.subject,
    body: input.body ?? { contentType: 'text', content: '' },
    start: input.start,
    end: input.end,
    webLink: `https://outlook.office365.com/calendar/item/fake${String(made)}event`,
    attendees: (input.attendees ?? []).map(({ emailAddress }) => ({
      emailAddress,
      type: 'required',
      status: { response: 'none' },
    })),
  }
}

export default {
  'search-messages': (given, signedIn) => ({
    value: page(kept(own(mailboxes, signedIn), mailFilters, given ?? {})).map(listed),
  }),
  'read-message': (given, signedIn) => {
    const input = given ?? {}
    const found = own(mailboxes, signedIn).find(({ id }) => id === input.id) ?? missing()
    const message = copy(found)
    delete message.isRead
    return message
  },
  'send-message': (given, signedIn) => {
    own(outbox, signedIn).push(copy(given ?? {}))
    return {}
  },
  'list-events': (given, signedIn) => {
    const input = given ?? {}
    const from = input.startDateTime === undefined ? '' : plain(input.startDateTime)
    const to = input.endDateTime === undefined ? '9999' : plain(input.endDateTime)
    const inside = own(calendars, signedIn).filter(
      ({ start, end }) => end.dateTime > from && start.dateTime < to,
    )
    return { value: page(inside) }
  },
  'create-event': (given, signedIn) => {
    const created = madeOf(given ?? {})
    own(calendars, signedIn).push(created)
    return created
  },
}
