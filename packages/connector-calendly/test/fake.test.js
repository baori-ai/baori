import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events, headers } from '../fake.js'

const USER = 'https://api.calendly.com/users/AAAAAAAAAAAAAAAA'
const ORG = 'https://api.calendly.com/organizations/BBBBBBBBBBBBBBBB'
const TYPE = 'https://api.calendly.com/event_types/CCCCCCCCCCCCCCCC'
const uris = (page) => page.collection.map(({ uri }) => uri.split('/').pop())

void test('AC-40: the fake reads the current user with the uris the event list takes', () => {
  const { resource } = fake['get-current-user']()
  assert.equal(resource.uri, USER)
  assert.equal(resource.current_organization, ORG)
})

void test('AC-40: events are listed for a user or organization, by time range, status and order, a page at a time', () => {
  const all = fake['list-scheduled-events']({ user: USER })
  assert.deepEqual(uris(all), ['FAFACBZZCZDCBQY1', 'GBGBDCAADAEDCRZ2', 'HCHCECBBEBFEDSA3'])
  assert.equal(all.pagination.next_page_token, null)
  const ranged = {
    organization: ORG,
    min_start_time: '2026-11-17T00:00:00Z',
    max_start_time: '2026-11-25T00:00:00Z',
  }
  assert.deepEqual(uris(fake['list-scheduled-events'](ranged)), ['GBGBDCAADAEDCRZ2'])
  const first = fake['list-scheduled-events']({ user: USER, count: 1, sort: 'start_time:desc' })
  assert.deepEqual(uris(first), ['HCHCECBBEBFEDSA3'])
  const next = { user: USER, count: 1, page_token: first.pagination.next_page_token }
  assert.deepEqual(uris(fake['list-scheduled-events'](next)), ['GBGBDCAADAEDCRZ2'])
  const other = 'https://api.calendly.com/users/ZZZZZZZZZZZZZZZZ'
  assert.deepEqual(uris(fake['list-scheduled-events']({ user: other })), [])
  const robin = { user: USER, invitee_email: 'robin.example@example.com', status: 'active' }
  assert.equal(fake['list-scheduled-events'](robin).collection.length >= 1, true)
  assert.deepEqual(
    uris(fake['list-scheduled-events']({ user: USER, invitee_email: 'x@y.example' })),
    [],
  )
  assert.throws(() => fake['list-scheduled-events'](), /400 Invalid Argument/u)
})

void test('AC-40: one event and its invitees are read, and an unknown event is a 404', () => {
  assert.equal(fake['get-scheduled-event']({ uuid: 'GBGBDCAADAEDCRZ2' }).resource.status, 'active')
  assert.throws(() => fake['get-scheduled-event']({ uuid: 'NOPE' }), /404 Resource Not Found/u)
  const page = fake['list-event-invitees']({
    uuid: 'GBGBDCAADAEDCRZ2',
    email: 'robin.example@example.com',
  })
  assert.equal(page.collection[0].name, 'Robin Example')
  assert.equal(page.collection[0].questions_and_answers[0].answer, 'My order')
  assert.deepEqual(
    fake['list-event-invitees']({ uuid: 'GBGBDCAADAEDCRZ2', status: 'canceled' }).collection,
    [],
  )
  assert.throws(() => fake['list-event-invitees']({}), /404/u)
})

void test('AC-30: a cancel takes its reason once, and a second cancel or a past event is refused as Calendly does', () => {
  const uuid = 'GBGBDCAADAEDCRZ2'
  const { resource } = fake['cancel-scheduled-event']({ uuid, reason: 'Something came up.' })
  assert.deepEqual(resource, {
    canceled_by: 'Sam Host',
    reason: 'Something came up.',
    canceler_type: 'host',
    created_at: '2026-11-17T09:00:00.000000Z',
  })
  const read = fake['get-scheduled-event']({ uuid }).resource
  assert.equal(read.status, 'canceled')
  assert.equal(read.invitees_counter.active, 0)
  assert.equal(
    fake['list-event-invitees']({ uuid }).collection[0].cancellation.reason,
    'Something came up.',
  )
  assert.throws(
    () => fake['cancel-scheduled-event']({ uuid, reason: 'Again.' }),
    /403 Permission Denied: Event is already canceled/u,
  )
  assert.throws(
    () => fake['cancel-scheduled-event']({ uuid: 'FAFACBZZCZDCBQY1' }),
    /Event in the past/u,
  )
  assert.equal(fake['cancel-scheduled-event']({ uuid: 'HCHCECBBEBFEDSA3' }).resource.reason, null)
})

void test('AC-40: a single-use link is made for a known event type only, each one new', () => {
  const ask = { max_event_count: '1', owner: TYPE, owner_type: 'EventType' }
  const one = fake['create-scheduling-link'](ask).resource
  const two = fake['create-scheduling-link'](ask).resource
  assert.match(one.booking_url, /^https:\/\/calendly\.com\/d\/fake-\d{4}\//u)
  assert.notEqual(one.booking_url, two.booking_url)
  assert.equal(one.owner, TYPE)
  assert.throws(() => fake['create-scheduling-link']({ ...ask, owner: USER }), /404/u)
})

void test('AC-20: each sample event names its type and creation time, and the cancel carries its cancellation', () => {
  assert.equal(events['invitee.created'].event, 'invitee.created')
  assert.equal(events['invitee.canceled'].payload.uri, events['invitee.created'].payload.uri)
  assert.notEqual(events['invitee.canceled'].created_at, events['invitee.created'].created_at)
  assert.equal(events['invitee.canceled'].payload.cancellation.canceler_type, 'invitee')
  assert.equal(headers['Content-Type'], 'application/json')
})
