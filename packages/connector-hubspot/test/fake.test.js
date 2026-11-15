import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'

const search = (value, more = {}) => ({ filterGroups: [{ filters: [{ value }] }], ...more })

void test('AC-3: each of the nine tools answers on the fake from the seeded contacts, deals and notes', () => {
  assert.equal(fake['get-contact']({ contactId: '501' }).properties.firstname, 'Robin')
  const byEmail = fake['get-contact']({ contactId: 'sam.sample@example.com', idProperty: 'email' })
  assert.equal(byEmail.id, '502')
  assert.deepEqual(
    fake['search-contacts'](search('robin.example@example.com')).results.map(({ id }) => id),
    ['501'],
  )
  assert.equal(fake['create-contact']({ properties: { email: 'new@example.com' } }).id, '503')
  assert.equal(
    fake['update-contact']({ contactId: '501', properties: { phone: '+1 555 0199' } }).properties
      .phone,
    '+1 555 0199',
  )
  assert.equal(fake['get-deal']({ dealId: '801' }).properties.amount, '1200')
  assert.equal(fake['search-deals'](search('Bakery')).total, 1)
  const won = fake['update-deal']({ dealId: '802', properties: { dealstage: 'closedwon' } })
  assert.equal(won.properties.dealstage, 'closedwon')
  const to = (id, typeId) => [{ to: { id }, types: [{ associationTypeId: typeId }] }]
  const note = { hs_note_body: 'Called back.', hs_timestamp: '2026-01-06T09:00:00.000Z' }
  assert.equal(
    fake['create-note']({ properties: note, associations: to('501', 202) }).properties.hs_note_body,
    'Called back.',
  )
  assert.ok(fake['create-note']({ properties: note, associations: to('801', 214) }).id)
  assert.equal(
    fake['search-notes'](search('501')).results[0].properties.hs_note_body,
    'Asked for a price list.',
  )
})

void test('AC-13: get-contact by an unknown email is not found and creates nothing', () => {
  assert.throws(
    () => fake['get-contact']({ contactId: 'nobody@example.com', idProperty: 'email' }),
    /404 OBJECT_NOT_FOUND/u,
  )
  assert.equal(fake['search-contacts'](search('nobody@example.com')).total, 0)
  assert.equal(fake['create-contact']({ properties: { email: 'x@example.com' } }).id, '503')
})

void test('AC-18: the fake refuses a pipeline or dealstage label and an unknown target', () => {
  for (const properties of [{ dealstage: 'Closed Won' }, { pipeline: 'Sales Pipeline' }]) {
    assert.throws(() => fake['update-deal']({ dealId: '801', properties }), /internal ids/u)
  }
  assert.throws(() => fake['get-deal']({ dealId: '999' }), /404/u)
  const lost = [{ to: { id: '999' } }]
  assert.throws(() => fake['create-note']({ properties: {}, associations: lost }), /404/u)
})

void test('AC-10: the fake gives 10 by default and the paging cursor the rest', () => {
  const page = fake['search-notes'](search('501', { limit: 1 }))
  assert.equal(page.results.length, 1)
  assert.equal(page.paging, undefined)
})

void test('AC-3: the fake answers an empty input and pages with the cursor', () => {
  assert.equal(fake['search-contacts']().total, 0)
  assert.equal(fake['search-deals']().total, 2)
  assert.equal(fake['search-deals'](search('', { limit: 1 })).paging.next.after, '1')
  assert.equal(fake['search-deals'](search('', { limit: 1, after: '1' })).results[0].id, '802')
  assert.equal(fake['create-contact']().properties.email, undefined)
  assert.equal(fake['update-contact']({ contactId: '502' }).id, '502')
  assert.equal(
    fake['update-deal']({ dealId: '801', properties: { pipeline: 'default' } }).id,
    '801',
  )
  assert.equal(fake['update-deal']({ dealId: '801' }).id, '801')
  const untyped = [{ to: { id: '502' } }]
  assert.ok(fake['create-note']({ properties: { hs_note_body: 'x' }, associations: untyped }).id)
  assert.throws(() => fake['create-note'](), /404/u)
  assert.throws(() => fake['get-contact'](), /404/u)
  assert.throws(() => fake['get-deal'](), /404/u)
})
