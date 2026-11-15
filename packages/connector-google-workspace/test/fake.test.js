import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'

const ann = { person: 'ann' }
const bob = { person: 'bob' }
const at = (dateTime) => ({ dateTime })

void test('AC-3: each of the five tools answers on the fake from the signed-in person own mailbox and calendar', () => {
  const annMail = fake['search-messages']({}, ann).messages.map(({ id }) => id)
  const bobMail = fake['search-messages']({}, bob).messages.map(({ id }) => id)
  assert.deepEqual(annMail, ['ann1', 'ann2'])
  assert.deepEqual(bobMail, ['bob1'])
  assert.equal(fake['read-message']({ id: 'ann1' }, ann).headers.subject, 'Invoice')
  assert.throws(() => fake['read-message']({ id: 'ann1' }, bob), /404/u)
  assert.equal(
    fake['send-message']({ to: ['x@example.com'], subject: 's', body: 'b' }, ann).labelIds[0],
    'SENT',
  )
  const summaries = (who) => fake['list-events']({}, who).items.map(({ summary }) => summary)
  assert.deepEqual(summaries(ann), ['Ann: supplier call'])
  assert.deepEqual(summaries(bob), ['Bob: stock count', 'Bob: returns review'])
  const made = fake['create-event'](
    {
      summary: 'Bob: planning',
      start: at('2026-11-18T09:00:00Z'),
      end: at('2026-11-18T10:00:00Z'),
      attendees: [{ email: 'ann@example.com' }],
    },
    bob,
  )
  assert.equal(made.attendees[0].responseStatus, 'needsAction')
  assert.ok(summaries(bob).includes('Bob: planning'))
  assert.ok(!summaries(ann).includes('Bob: planning'))
})

void test('AC-3: search filters by sender, subject word and days, and list-events by time', () => {
  const ids = (input) => fake['search-messages'](input, ann).messages.map(({ id }) => id)
  assert.deepEqual(ids({ from: 'robin@example.com' }), ['ann2'])
  assert.deepEqual(ids({ subject: 'invoice' }), ['ann1'])
  assert.deepEqual(ids({ after: '2026/11/05' }), ['ann2'])
  assert.deepEqual(ids({ before: '2026/11/05', maxResults: 1 }), ['ann1'])
  const window = { timeMin: '2026-11-17T00:00:00Z', timeMax: '2026-11-18T00:00:00Z' }
  assert.equal(fake['list-events'](window, bob).items[0].summary, 'Bob: returns review')
})

void test('AC-3: a call with no person signed in reads only the sample mailbox and an empty calendar', () => {
  assert.equal(fake['read-message']({ id: 'sample1' }).text, 'A sample.')
  assert.deepEqual(fake['list-events']().items, [])
  assert.equal(fake['search-messages']().resultSizeEstimate, 1)
  assert.throws(() => fake['read-message'](), /404/u)
  assert.throws(() => fake['create-event'](), /400/u)
  assert.ok(fake['send-message']().id)
  assert.ok(
    fake['create-event']({ start: at('2026-11-18T09:00:00Z'), end: at('2026-11-18T10:00:00Z') }).id,
  )
})

void test('AC-3: every tool of the fake takes the signed-in person, so a run with no person is refused before it', () => {
  for (const [name, answer] of Object.entries(fake)) assert.equal(answer.length, 2, name)
})
