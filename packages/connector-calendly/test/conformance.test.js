import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectorSuite } from 'baori/connector'

import * as support from '../../../test/connectors/package-support.js'
import fake from '../fake.js'
import { connector } from '../index.js'

const calendly = support.connectorPackage(import.meta.dirname)
const { spec, operationOf, folder } = calendly
connectorSuite(folder)

const USER = 'https://api.calendly.com/users/AAAAAAAAAAAAAAAA'
const EVENT = 'GBGBDCAADAEDCRZ2'
const callsOf = ([path, item]) =>
  Object.keys(item).map((method) => `${method.toUpperCase()} ${path}`)
const bodyOf = (tool) => operationOf(tool).requestBody?.content['application/json'].schema
const parameterOf = (tool, name) => operationOf(tool).parameters.find((one) => one.name === name)
const matches = (schema, value) => new RegExp(schema.pattern, 'u').test(value)

void test('AC-18: the connector suite passes on @baori/connector-calendly and fails on a broken package', async () => {
  await support.assertSuiteHolds(folder, connector)
})

void test('AC-40: every tool answers on the fake with fetch refusing, so Play needs no key', async () => {
  await support.assertFakeOffline(folder, connector, {
    ...fake,
    'list-scheduled-events': () => fake['list-scheduled-events']({ user: USER }),
    'get-scheduled-event': () => fake['get-scheduled-event']({ uuid: EVENT }),
    'list-event-invitees': () => fake['list-event-invitees']({ uuid: EVENT }),
    'cancel-scheduled-event': () =>
      fake['cancel-scheduled-event']({ uuid: 'HCHCECBBEBFEDSA3', reason: 'Double booked.' }),
    'create-scheduling-link': () =>
      fake['create-scheduling-link']({
        max_event_count: '1',
        owner: 'https://api.calendly.com/event_types/CCCCCCCCCCCCCCCC',
        owner_type: 'EventType',
      }),
  })
})

void test('AC-27: every call goes to api.calendly.com, and none books, deletes data or manages webhooks', () => {
  assert.deepEqual(
    spec.servers.map(({ url }) => url),
    ['https://api.calendly.com'],
  )
  assert.deepEqual(Object.entries(spec.paths).flatMap(callsOf).sort(), [
    'GET /scheduled_events',
    'GET /scheduled_events/{uuid}',
    'GET /scheduled_events/{uuid}/invitees',
    'GET /users/me',
    'POST /scheduled_events/{uuid}/cancellation',
    'POST /scheduling_links',
  ])
  for (const path of Object.keys(spec.paths))
    assert.equal(
      /^\/invitees|webhook|data_compliance|no_show|shares|event_types/u.test(path),
      false,
      path,
    )
})

void test('AC-41: an event id, a uri and a time can never name another path, host or resource', () => {
  const uuid = parameterOf('get-scheduled-event', 'uuid').schema
  for (const good of [EVENT, '01234567-89ab-cdef-0123-456789abcdef'])
    assert.equal(matches(uuid, good), true, good)
  for (const bad of ['', 'GBGB/../x', 'GBGB?x=1', 'GB GB', 'a'.repeat(65)])
    assert.equal(matches(uuid, bad), false, bad)
  for (const tool of ['list-event-invitees', 'cancel-scheduled-event'])
    assert.deepEqual(parameterOf(tool, 'uuid').schema, uuid, tool)
  const user = parameterOf('list-scheduled-events', 'user').schema
  const org = parameterOf('list-scheduled-events', 'organization').schema
  assert.equal(matches(user, USER), true)
  assert.equal(matches(org, 'https://api.calendly.com/organizations/BBBBBBBBBBBBBBBB'), true)
  for (const bad of [
    'https://evil.example.com/users/AAAA',
    'https://api.calendly.com/users/AAAA/../x',
    'https://api.calendly.com/organizations/BBBB',
    `${USER}?x=1`,
  ])
    assert.equal(matches(user, bad), false, bad)
  assert.equal(matches(org, USER), false)
  const time = parameterOf('list-scheduled-events', 'min_start_time').schema
  assert.equal(matches(time, '2026-11-17T09:00:00.000000Z'), true)
  assert.equal(matches(time, '2026-11-17T09:00:00+01:00'), false)
  const owner = bodyOf('create-scheduling-link').properties.owner
  assert.equal(matches(owner, 'https://api.calendly.com/event_types/CCCCCCCCCCCCCCCC'), true)
  assert.equal(matches(owner, USER), false)
  assert.equal(parameterOf('list-scheduled-events', 'count').schema.maximum, 100)
})

void test("AC-30: each tool takes only its own fields, so no tool can do another tool's work", () => {
  const own = {
    'get-current-user': [],
    'list-scheduled-events': [
      'user',
      'organization',
      'invitee_email',
      'status',
      'min_start_time',
      'max_start_time',
      'sort',
      'count',
      'page_token',
    ].map((name) => `query:${name}`),
    'get-scheduled-event': ['path:uuid'],
    'list-event-invitees': [
      'path:uuid',
      ...['status', 'email', 'sort', 'count', 'page_token'].map((name) => `query:${name}`),
    ],
    'cancel-scheduled-event': ['path:uuid'],
    'create-scheduling-link': [],
  }
  for (const [tool, wanted] of Object.entries(own)) {
    const named = (operationOf(tool).parameters ?? []).map(
      ({ name, in: where }) => `${where}:${name}`,
    )
    assert.deepEqual(named, wanted, tool)
  }
  for (const tool of ['get-current-user', 'list-scheduled-events', 'get-scheduled-event'])
    assert.equal(bodyOf(tool), undefined, tool)
  assert.equal(bodyOf('list-event-invitees'), undefined)
})

void test("AC-30: the cancel and link bodies hold only their own fields, so neither does the other's work", () => {
  const cancel = bodyOf('cancel-scheduled-event')
  assert.equal(cancel.additionalProperties, false)
  assert.deepEqual(Object.keys(cancel.properties), ['reason'])
  assert.deepEqual(cancel.required, ['reason'])
  assert.equal(cancel.properties.reason.maxLength, 10000)
  const link = bodyOf('create-scheduling-link')
  assert.equal(link.additionalProperties, false)
  assert.deepEqual(Object.keys(link.properties), ['max_event_count', 'owner', 'owner_type'])
  assert.deepEqual(link.required, ['max_event_count', 'owner', 'owner_type'])
  assert.deepEqual(link.properties.max_event_count.enum, ['1'])
  assert.deepEqual(link.properties.owner_type.enum, ['EventType'])
  for (const wider of ['owner', 'max_event_count', 'invitee', 'start_time'])
    assert.equal(Object.hasOwn(cancel.properties, wider), false, wider)
  for (const wider of ['reason', 'uuid', 'name', 'duration', 'availability_rule'])
    assert.equal(Object.hasOwn(link.properties, wider), false, wider)
})
