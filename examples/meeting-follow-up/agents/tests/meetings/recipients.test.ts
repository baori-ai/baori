import assert from 'node:assert/strict'
import { test } from 'node:test'

import { onlyAttendees } from '../../app/meetings/lib/recipients.js'

const attendees = ['ana@example.com', 'ben@example.com']
const to = (...addresses: string[]): object[] =>
  addresses.map((address) => ({ emailAddress: { address } }))

// @obligation AC-14
void test('AC-14: a draft to someone who did not attend is refused', () => {
  assert.equal(onlyAttendees(to('mallory@example.net'), attendees), false)
})

// @obligation AC-14
void test('AC-14: a draft to an attendee and a stranger together is refused', () => {
  assert.equal(onlyAttendees(to('ana@example.com', 'mallory@example.net'), attendees), false)
})

// @obligation AC-14
void test('AC-14: a draft to nobody is refused', () => {
  assert.equal(onlyAttendees([], attendees), false)
})

// @obligation AC-14
void test('AC-14: recipients that are not a list are refused', () => {
  for (const value of [
    undefined,
    null,
    'ana@example.com',
    { emailAddress: { address: 'ana@example.com' } },
  ]) {
    assert.equal(onlyAttendees(value, attendees), false, JSON.stringify(value))
  }
})

// @obligation AC-14
void test('AC-14: a recipient with no text address is refused', () => {
  assert.equal(onlyAttendees([{ emailAddress: {} }], attendees), false)
  assert.equal(onlyAttendees([null], attendees), false)
})

// @obligation AC-14
void test('AC-14: attendees match ignoring case', () => {
  assert.equal(onlyAttendees(to('Ana@Example.com', 'BEN@example.COM'), attendees), true)
})
