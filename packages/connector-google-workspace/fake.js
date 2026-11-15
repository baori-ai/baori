const mail = ([id, from, to, subject, day, text]) => ({
  id,
  threadId: `t${id}`,
  headers: { from, to, subject, date: `${day} 09:00:00 +0000` },
  day,
  text,
})

const mailboxes = new Map(
  Object.entries({
    ann: [
      mail([
        'ann1',
        'supplier@example.com',
        'ann@example.com',
        'Invoice',
        '2026/11/02',
        'The invoice is attached.',
      ]),
      mail([
        'ann2',
        'robin@example.com',
        'ann@example.com',
        'Lunch',
        '2026/11/09',
        'Lunch on Friday?',
      ]),
    ],
    bob: [
      mail([
        'bob1',
        'stock@example.com',
        'bob@example.com',
        'Count',
        '2026/11/10',
        'Count on Monday.',
      ]),
    ],
    undefined: [
      mail([
        'sample1',
        'sender@example.com',
        'person@example.com',
        'Sample',
        '2026/01/01',
        'A sample.',
      ]),
    ],
  }),
)

const event = (id, summary, start) => ({
  id,
  status: 'confirmed',
  summary,
  start: { dateTime: start },
  end: {
    dateTime: start.replace(
      /T(\d{2})/u,
      (_, hour) => `T${String(Number(hour) + 1).padStart(2, '0')}`,
    ),
  },
  attendees: [],
})

const calendars = new Map(
  Object.entries({
    ann: [event('ann1event', 'Ann: supplier call', '2026-11-16T09:00:00Z')],
    bob: [
      event('bob1event', 'Bob: stock count', '2026-11-16T10:00:00Z'),
      event('bob2event', 'Bob: returns review', '2026-11-17T14:00:00Z'),
    ],
    undefined: [],
  }),
)

const sent = new Map()
let made = 0

const own = (books, signedIn) => {
  const person = String(Object(signedIn).person)
  return books.get(person) ?? books.set(person, []).get(person)
}

const notFound = () => {
  throw new Error('404 Requested entity was not found.')
}

const mailFilters = {
  from: (message, value) => message.headers.from === value,
  subject: (message, value) => message.headers.subject.toLowerCase().includes(value.toLowerCase()),
  after: (message, value) => message.day > value,
  before: (message, value) => message.day < value,
}

const eventFilters = {
  timeMin: (item, value) => item.start.dateTime >= value,
  timeMax: (item, value) => item.start.dateTime < value,
}

const kept = (list, filters, input) =>
  list.filter((one) =>
    Object.entries(filters)
      .map(([name, test]) => input[name] === undefined || test(one, input[name]))
      .every(Boolean),
  )

const page = (list, size = 10) => list.slice(0, size)

export default {
  'search-messages': (given, signedIn) => {
    const input = given ?? {}
    const found = kept(own(mailboxes, signedIn), mailFilters, input)
    const messages = page(found, input.maxResults).map(({ id, threadId }) => ({ id, threadId }))
    return { messages, resultSizeEstimate: found.length }
  },
  'read-message': (given, signedIn) => {
    const input = given ?? {}
    const found = own(mailboxes, signedIn).find(({ id }) => id === input.id) ?? notFound()
    const { id, threadId, headers, text } = found
    return { id, threadId, headers: { ...headers }, text, truncated: false }
  },
  'send-message': (given, signedIn) => {
    const input = given ?? {}
    made += 1
    const id = `sent${String(made)}`
    own(sent, signedIn).push({ id, ...input })
    return { id, threadId: `t${id}`, labelIds: ['SENT'] }
  },
  'list-events': (given, signedIn) => {
    const input = given ?? {}
    return { items: page(kept(own(calendars, signedIn), eventFilters, input), input.maxResults) }
  },
  'create-event': (given, signedIn) => {
    const input = given ?? {}
    if (input.start?.dateTime === undefined || input.end?.dateTime === undefined) {
      throw new Error('400 Missing start or end time.')
    }
    made += 1
    const attendees = (input.attendees ?? []).map(({ email }) => ({
      email,
      responseStatus: 'needsAction',
    }))
    const created = {
      id: `fake${String(made)}event`,
      status: 'confirmed',
      summary: input.summary,
      start: input.start,
      end: input.end,
      attendees,
    }
    own(calendars, signedIn).push(created)
    return created
  },
}
