import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'
import { connector } from '../index.js'

const ann = { person: 'ann' }
const bob = { person: 'bob' }
const at = (dateTime) => ({ dateTime, timeZone: 'UTC' })
const to = (address) => ({ emailAddress: { address } })

void test('AC-40: every declared tool answers on the fake from the signed-in person own mailbox and calendar', () => {
  assert.deepEqual(Object.keys(fake), Object.keys(connector.tools))
  const ids = (who, input = {}) => fake['search-messages'](input, who).value.map(({ id }) => id)
  assert.deepEqual(ids(ann), ['ann2', 'ann1'])
  assert.deepEqual(ids(bob), ['bob1'])
  assert.equal(fake['read-message']({ id: 'ann1' }, ann).subject, 'Invoice')
  assert.throws(() => fake['read-message']({ id: 'ann1' }, bob), /404/u)
  const message = { subject: 's', body: { content: 'b' }, toRecipients: [to('x@example.com')] }
  assert.deepEqual(fake['send-message']({ message }, ann), {})
  const subjects = (who) => fake['list-events']({}, who).value.map(({ subject }) => subject)
  assert.deepEqual(subjects(ann), ['Ann: supplier call'])
  assert.deepEqual(subjects(bob), ['Bob: stock count', 'Bob: returns review'])
  const made = fake['create-event'](
    {
      subject: 'Bob: planning',
      start: at('2026-11-18T09:00:00'),
      end: at('2026-11-18T10:00:00'),
      attendees: [to('ann@example.com')],
    },
    bob,
  )
  assert.equal(made.attendees[0].status.response, 'none')
  assert.ok(subjects(bob).includes('Bob: planning'))
  assert.ok(!subjects(ann).includes('Bob: planning'))
})

void test('AC-40: search filters by sender, subject word and days, and list-events by its window', () => {
  const ids = (input) => fake['search-messages'](input, ann).value.map(({ id }) => id)
  assert.deepEqual(ids({ from: 'robin@example.com' }), ['ann2'])
  assert.deepEqual(ids({ subject: 'invoice' }), ['ann1'])
  assert.deepEqual(ids({ after: '2026-11-05' }), ['ann2'])
  assert.deepEqual(ids({ before: '2026-11-05' }), ['ann1'])
  assert.equal(fake['search-messages']({}, ann).value[0].bodyPreview, 'Lunch on Friday?')
  const window = { startDateTime: '2026-11-17T00:00:00Z', endDateTime: '2026-11-18T00:00:00+00:00' }
  assert.deepEqual(
    fake['list-events'](window, bob).value.map(({ id }) => id),
    ['bob2event'],
  )
})

void test('AC-40: a call with no person signed in reads only the sample mailbox and an empty calendar', () => {
  assert.equal(fake['read-message']({ id: 'sample1' }).body.content, 'A sample.')
  assert.equal(fake['read-message']({ id: 'sample1' }).isRead, undefined)
  assert.deepEqual(fake['list-events']().value, [])
  assert.equal(fake['search-messages']().value.length, 1)
  assert.throws(() => fake['read-message'](), /404/u)
  assert.throws(() => fake['create-event'](), /400/u)
  assert.deepEqual(fake['send-message'](), {})
  const made = fake['create-event']({
    start: at('2026-11-18T09:00:00'),
    end: at('2026-11-18T10:00:00'),
    body: { contentType: 'Text', content: 'Agenda' },
  })
  assert.equal(made.body.content, 'Agenda')
  assert.deepEqual(made.attendees, [])
})

void test('AC-40: every tool of the fake takes the signed-in person, so a run with no person is refused before it', () => {
  for (const [name, answer] of Object.entries(fake)) assert.equal(answer.length, 2, name)
})
