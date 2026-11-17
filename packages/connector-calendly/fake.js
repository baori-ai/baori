import { user } from './events.js'

export { events, headers } from './events.js'

const API = 'https://api.calendly.com'
const NOW = '2026-11-17T09:00:00.000000Z'
const { uri: USER, current_organization: ORG } = user
const TYPE = `${API}/event_types/CCCCCCCCCCCCCCCC`

const host = { user: USER, user_email: user.email, user_name: user.name }

const eventOf = (id, start, fields) => ({
  uri: `${API}/scheduled_events/${id}`,
  name: '30 Minute Meeting',
  meeting_notes_plain: null,
  status: 'active',
  start_time: `${start}:00:00.000000Z`,
  end_time: `${start}:30:00.000000Z`,
  event_type: TYPE,
  location: {
    type: 'google_conference',
    location: null,
    join_url: 'https://meet.example.com/abc-defg-hij',
  },
  invitees_counter: { total: 1, active: 1, limit: 1 },
  created_at: '2026-11-10T08:00:00.000000Z',
  updated_at: '2026-11-10T08:00:00.000000Z',
  event_memberships: [host],
  event_guests: [],
  ...fields,
})

const scheduled = new Map(
  [
    eventOf('GBGBDCAADAEDCRZ2', '2026-11-24T10'),
    eventOf('HCHCECBBEBFEDSA3', '2026-11-25T14', { name: 'Intro call' }),
    eventOf('FAFACBZZCZDCBQY1', '2026-11-03T09'),
  ].map((one) => [one.uri.split('/').pop(), one]),
)

const inviteeOf = (event) => ({
  uri: `${event.uri}/invitees/AAAAAAAAAAAAAAAA`,
  email: 'robin.example@example.com',
  first_name: 'Robin',
  last_name: 'Example',
  name: 'Robin Example',
  status: event.status,
  questions_and_answers: [
    { question: 'What would you like to discuss?', answer: 'My order', position: 0 },
  ],
  timezone: 'Europe/Amsterdam',
  event: event.uri,
  created_at: event.created_at,
  updated_at: event.updated_at,
  text_reminder_number: null,
  rescheduled: false,
  old_invitee: null,
  new_invitee: null,
  cancel_url: 'https://calendly.com/cancellations/AAAAAAAAAAAAAAAA',
  reschedule_url: 'https://calendly.com/reschedulings/AAAAAAAAAAAAAAAA',
  ...(event.cancellation === undefined ? {} : { cancellation: event.cancellation }),
})

const fail = (status, title, message) => {
  throw new Error(`${status} ${title}: ${message}`)
}

const eventAt = (uuid) =>
  scheduled.get(String(uuid)) ??
  fail(404, 'Resource Not Found', 'The server could not find the requested resource.')

const paged = (rows, input) => {
  const start = Math.max(Number.parseInt(input.page_token ?? '0', 10) || 0, 0)
  const size = Number(input.count ?? 20)
  const next = start + size < rows.length ? String(start + size) : null
  return {
    collection: rows.slice(start, start + size),
    pagination: {
      count: Math.min(size, rows.length - start),
      next_page: null,
      next_page_token: next,
    },
  }
}

const within = (one, input) =>
  (input.status === undefined || one.status === input.status) &&
  (input.min_start_time === undefined || one.start_time > input.min_start_time) &&
  (input.max_start_time === undefined || one.start_time < input.max_start_time) &&
  (input.invitee_email === undefined || inviteeOf(one).email === input.invitee_email)

function listScheduledEvents(input = {}) {
  if (input.user === undefined && input.organization === undefined) {
    fail(400, 'Invalid Argument', 'One of user, organization or group is required.')
  }
  const owned = input.user === undefined ? input.organization === ORG : input.user === USER
  const rows = [...scheduled.values()].filter((one) => owned && within(one, input))
  rows.sort((a, b) => a.start_time.localeCompare(b.start_time))
  if (input.sort === 'start_time:desc') rows.reverse()
  return paged(rows, input)
}

function listEventInvitees(input = {}) {
  const invitee = inviteeOf(eventAt(input.uuid))
  const kept =
    (input.status === undefined || invitee.status === input.status) &&
    (input.email === undefined || invitee.email === input.email)
  return paged(kept ? [invitee] : [], input)
}

function cancelScheduledEvent(input = {}) {
  const event = eventAt(input.uuid)
  if (event.status === 'canceled') fail(403, 'Permission Denied', 'Event is already canceled')
  if (event.start_time < NOW) fail(403, 'Permission Denied', 'Event in the past')
  const cancellation = {
    canceled_by: user.name,
    reason: input.reason ?? null,
    canceler_type: 'host',
    created_at: NOW,
  }
  const counter = { ...event.invitees_counter, active: 0 }
  scheduled.set(String(input.uuid), {
    ...event,
    status: 'canceled',
    invitees_counter: counter,
    cancellation,
  })
  return { resource: cancellation }
}

let links = 0

function createSchedulingLink(input = {}) {
  if (input.owner !== TYPE)
    fail(404, 'Resource Not Found', 'The server could not find the requested resource.')
  links += 1
  return {
    resource: {
      booking_url: `https://calendly.com/d/fake-${String(links).padStart(4, '0')}/30-minute-meeting`,
      owner: TYPE,
      owner_type: 'EventType',
    },
  }
}

export default {
  'get-current-user': () => ({ resource: user }),
  'list-scheduled-events': listScheduledEvents,
  'get-scheduled-event': (input = {}) => ({ resource: eventAt(input.uuid) }),
  'list-event-invitees': listEventInvitees,
  'cancel-scheduled-event': cancelScheduledEvent,
  'create-scheduling-link': createSchedulingLink,
}
