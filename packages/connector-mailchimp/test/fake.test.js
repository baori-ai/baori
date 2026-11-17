import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'

const ROBIN = 'robin.example@example.com'
const HASH = '0d9e2dc0ac5e14d8a2b5a0ab6b0e2d6f'

void test('AC-40: the fake reads an audience and a member by email or its hash, in the 3.0 shape', () => {
  assert.equal(fake['get-list']().name, 'Shop newsletter')
  assert.equal(fake['get-list']({ list_id: 'a6b5da1054' }).stats.member_count, 1)
  const robin = fake['get-member']({ subscriber_hash: 'Robin.Example@example.com' })
  assert.match(robin.id, /^[0-9a-f]{32}$/u)
  assert.equal(fake['get-member']({ subscriber_hash: robin.id }).email_address, ROBIN)
  assert.equal(robin.merge_fields.FNAME, 'Robin')
})

void test('AC-40: an unknown audience or member is refused with a 404 as Mailchimp does', () => {
  assert.throws(() => fake['get-list']({ list_id: 'nolist' }), /404 Resource Not Found/u)
  assert.throws(() => fake['get-member']({ subscriber_hash: HASH }), /404/u)
  assert.throws(() => fake['get-member']({}), /404/u)
  assert.throws(() => fake['tag-member']({ list_id: 'nolist', subscriber_hash: HASH }), /404/u)
})

void test('AC-40: an upsert adds a new member with its status if new, then updates it, and the email must match', () => {
  const sam = 'sam.example@example.com'
  const added = fake['upsert-member']({
    subscriber_hash: sam,
    email_address: sam,
    status_if_new: 'pending',
    merge_fields: { FNAME: 'Sam' },
  })
  assert.equal(added.status, 'pending')
  assert.deepEqual(added.tags, [])
  const changed = fake['upsert-member']({
    subscriber_hash: added.id,
    email_address: sam,
    status_if_new: 'subscribed',
    status: 'unsubscribed',
    language: 'nl',
    email_type: 'text',
  })
  assert.equal(changed.status, 'unsubscribed')
  assert.equal(changed.merge_fields.FNAME, 'Sam')
  assert.equal(changed.language, 'nl')
  const kept = fake['upsert-member']({
    subscriber_hash: sam,
    email_address: sam,
    status_if_new: 'subscribed',
  })
  assert.equal(kept.status, 'unsubscribed')
  const plain = fake['upsert-member']({
    subscriber_hash: 'new.one@example.com',
    email_address: 'new.one@example.com',
  })
  assert.equal(plain.status, 'pending')
  assert.throws(
    () => fake['upsert-member']({ subscriber_hash: ROBIN, email_address: sam }),
    /400 Invalid Resource/u,
  )
  assert.throws(() => fake['upsert-member']({}), /400/u)
})

void test('AC-40: tags are added and removed on one member and the answer is empty, as the 204 is', () => {
  const id = fake['get-member']({ subscriber_hash: ROBIN }).id
  const answer = fake['tag-member']({
    subscriber_hash: id,
    tags: [
      { name: 'vip', status: 'active' },
      { name: 'customer', status: 'inactive' },
    ],
  })
  assert.deepEqual(answer, {})
  const robin = fake['get-member']({ subscriber_hash: ROBIN })
  assert.deepEqual(
    robin.tags.map(({ name }) => name),
    ['vip'],
  )
  assert.equal(robin.tags_count, 1)
  assert.deepEqual(fake['tag-member']({ subscriber_hash: id }), {})
})

void test('AC-40: campaigns are listed a page at a time, by status and audience', () => {
  const ids = (input) => fake['list-campaigns'](input).campaigns.map(({ id }) => id)
  assert.deepEqual(ids(), ['42694e9e57', '5b7c1d2e3f'])
  assert.deepEqual(ids({ status: 'sent' }), ['42694e9e57'])
  assert.deepEqual(ids({ list_id: 'other' }), [])
  assert.deepEqual(ids({ count: 1, offset: 1 }), ['5b7c1d2e3f'])
  assert.equal(fake['list-campaigns']({ status: 'save' }).total_items, 1)
})
