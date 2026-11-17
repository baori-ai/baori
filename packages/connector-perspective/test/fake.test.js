import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake, { notice } from '../fake.js'

const FUNNEL = 'fnl_example01'

void test('AC-40: the fake reads each contact of its one funnel in the { data } shape', () => {
  const read = fake['get-contact']({ funnelId: FUNNEL, contactId: 'cnt_example501' })
  assert.equal(read.data.firstName, 'Robin')
  assert.equal(read.data.address.city, 'Berlin')
  const other = fake['get-contact']({ funnelId: FUNNEL, contactId: 'cnt_example502' })
  assert.equal(other.data.email, 'sam.sample@example.com')
})

void test('AC-40: the fake refuses another funnel, an unknown contact and an empty input as 404', () => {
  assert.throws(
    () => fake['get-contact']({ funnelId: 'fnl_other', contactId: 'cnt_example501' }),
    /404 Not Found: no funnel/u,
  )
  assert.throws(
    () => fake['get-contact']({ funnelId: FUNNEL, contactId: notice.id }),
    /404 Not Found: no contact/u,
  )
  assert.throws(() => fake['get-contact'](), /404/u)
})

void test('AC-55: the sample notice carries the contact id the fake reads, and its session id is not a contact', () => {
  assert.equal(typeof notice.funnelName, 'string')
  assert.equal(Object.hasOwn(notice, 'funnelId'), false)
  const read = fake['get-contact']({ funnelId: FUNNEL, contactId: notice.contactId })
  assert.equal(read.data.id, notice.contactId)
})
