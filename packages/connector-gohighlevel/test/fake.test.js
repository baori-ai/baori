import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { events } from '../fake.js'
import { connector } from '../index.js'

const LOCATION = 'exampleLocation01'

void test('AC-40: the fake reads, searches and pages contacts in its one location', () => {
  assert.equal(fake['get-contact']({ contactId: 'exampleContact501' }).contact.firstName, 'Robin')
  const all = fake['search-contacts']({ locationId: LOCATION, pageLimit: 20 })
  assert.equal(all.total, 2)
  const found = fake['search-contacts']({ locationId: LOCATION, query: 'Sample', pageLimit: 1 })
  assert.deepEqual(
    found.contacts.map(({ id }) => id),
    ['exampleContact502'],
  )
  const second = fake['search-contacts']({ locationId: LOCATION, pageLimit: 1, page: 2 })
  assert.equal(second.contacts[0].id, 'exampleContact502')
  assert.throws(() => fake['search-contacts']({ locationId: 'other' }), /403/u)
  assert.throws(() => fake['get-contact']({ contactId: 'nobody' }), /no contact/u)
  assert.throws(() => fake['get-contact'](), /no contact/u)
})

void test('AC-40: the fake writes a contact, a change, a note and tags, and refuses an unknown contact', () => {
  const made = fake['create-contact']({ locationId: LOCATION, email: 'new@example.com' })
  assert.equal(made.contact.email, 'new@example.com')
  assert.equal(made.contact.locationId, LOCATION)
  assert.throws(() => fake['create-contact']({ locationId: 'other' }), /403/u)
  assert.throws(() => fake['create-contact'](), /403/u)
  const changed = fake['update-contact']({ contactId: 'exampleContact502', phone: '+1 555 0199' })
  assert.equal(changed.contact.phone, '+1 555 0199')
  assert.equal(changed.succeded, true)
  const note = fake['create-note']({ contactId: 'exampleContact501', body: 'Called back.' })
  assert.equal(note.note.body, 'Called back.')
  assert.deepEqual(
    fake['add-tags']({ contactId: 'exampleContact501', tags: ['vip', 'lead'] }).tags,
    ['lead', 'vip'],
  )
  assert.deepEqual(fake['add-tags']({ contactId: 'exampleContact502' }).tags, [])
  assert.throws(() => fake['update-contact'](), /no contact/u)
  assert.throws(() => fake['create-note'](), /no contact/u)
  assert.throws(() => fake['add-tags'](), /no contact/u)
})

void test('AC-40: the fake reads an opportunity with its contact and searches by each filter', () => {
  const read = fake['get-opportunity']({ id: 'exampleOpportunity801' })
  assert.equal(read.opportunity.contact.email, 'robin.example@example.com')
  assert.throws(() => fake['get-opportunity']({ id: 'none' }), /no opportunity/u)
  assert.throws(() => fake['get-opportunity'](), /no opportunity/u)
  const ids = (input) =>
    fake['search-opportunities']({ location_id: LOCATION, ...input }).opportunities.map(
      ({ id }) => id,
    )
  assert.deepEqual(ids({}), ['exampleOpportunity801', 'exampleOpportunity802'])
  assert.deepEqual(ids({ q: 'ovens' }), ['exampleOpportunity801'])
  assert.deepEqual(ids({ status: 'won' }), ['exampleOpportunity802'])
  assert.deepEqual(ids({ status: 'all' }).length, 2)
  assert.deepEqual(ids({ pipeline_id: 'examplePipeline1', pipeline_stage_id: 'exampleStageNew' }), [
    'exampleOpportunity801',
  ])
  assert.deepEqual(ids({ contact_id: 'exampleContact502' }), ['exampleOpportunity802'])
  const first = fake['search-opportunities']({ location_id: LOCATION, limit: 1 })
  assert.deepEqual(first.meta, { total: 2, currentPage: 1, nextPage: 2, prevPage: null })
  const last = fake['search-opportunities']({ location_id: LOCATION, limit: 1, page: 2 })
  assert.deepEqual(last.meta, { total: 2, currentPage: 2, nextPage: null, prevPage: 1 })
  assert.throws(() => fake['search-opportunities'](), /403/u)
  assert.throws(() => fake['search-contacts'](), /403/u)
})

void test('AC-55: the package declares its seven events with HighLevel names, each with a sample that fits', () => {
  const names = [
    'ContactCreate',
    'ContactUpdate',
    'ContactTagUpdate',
    'NoteCreate',
    'OpportunityCreate',
    'OpportunityStageUpdate',
    'OpportunityStatusUpdate',
  ]
  assert.deepEqual(Object.keys(connector.webhook.events.emits), names)
  assert.deepEqual(Object.keys(events), names)
  for (const [name, sample] of Object.entries(events)) {
    assert.equal(sample.type, name)
    for (const field of connector.webhook.events.emits[name].required) {
      assert.equal(typeof sample[field], 'string', `${name} ${field}`)
    }
    assert.equal(typeof sample.webhookId, 'string')
  }
})
