const API = 'https://api.calendly.com'
const EVENT = `${API}/scheduled_events/GBGBDCAADAEDCRZ2`
const INVITEE = `${EVENT}/invitees/AAAAAAAAAAAAAAAA`

const booking = {
  uri: INVITEE,
  email: 'robin.example@example.com',
  name: 'Robin Example',
  status: 'active',
  event: EVENT,
  cancel_url: 'https://calendly.com/cancellations/AAAAAAAAAAAAAAAA',
  reschedule_url: 'https://calendly.com/reschedulings/AAAAAAAAAAAAAAAA',
  rescheduled: false,
  scheduled_event: {
    uri: EVENT,
    name: '30 Minute Meeting',
    start_time: '2026-11-24T10:00:00.000000Z',
    end_time: '2026-11-24T10:30:00.000000Z',
    event_type: `${API}/event_types/CCCCCCCCCCCCCCCC`,
  },
}

export const user = {
  uri: `${API}/users/AAAAAAAAAAAAAAAA`,
  name: 'Sam Host',
  slug: 'sam-host',
  email: 'sam.host@example.com',
  scheduling_url: 'https://calendly.com/sam-host',
  timezone: 'Europe/Amsterdam',
  time_notation: '24h',
  avatar_url: null,
  created_at: '2026-01-05T10:00:00.000000Z',
  updated_at: '2026-01-05T10:00:00.000000Z',
  current_organization: `${API}/organizations/BBBBBBBBBBBBBBBB`,
  resource_type: 'User',
  locale: 'en',
}

const created_by = user.uri

export const events = {
  'invitee.created': {
    event: 'invitee.created',
    created_at: '2026-11-17T09:00:00.000000Z',
    created_by,
    payload: booking,
  },
  'invitee.canceled': {
    event: 'invitee.canceled',
    created_at: '2026-11-17T09:30:00.000000Z',
    created_by,
    payload: {
      ...booking,
      status: 'canceled',
      cancellation: {
        canceled_by: 'Robin Example',
        reason: 'Something came up.',
        canceler_type: 'invitee',
      },
    },
  },
}

export const headers = {
  'Content-Type': 'application/json',
}
