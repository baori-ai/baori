import assert from 'node:assert/strict'
import { test } from 'node:test'

import fake from '../fake.js'

const at = { owner: 'octo-example', repo: 'widgets' }

void test('AC-16: each of the five tools answers on the fake from seeded issues, pull requests and comments', () => {
  const seven = fake['get-issue']({ ...at, issue_number: 7 })
  assert.equal(seven.title, 'The checkout button does nothing')
  assert.equal(seven.comments, 1)
  assert.equal(fake['get-pull-request']({ ...at, pull_number: 12 }).head.ref, 'fix-checkout')
  const pulls = fake['search-issues']({ type: 'pull-request' }).items
  assert.deepEqual(
    pulls.map(({ number }) => number),
    [12],
  )
  assert.ok(pulls[0].pull_request.url.endsWith('/pulls/12'))
  const comment = fake['add-comment']({ ...at, issue_number: 7, body: 'Thanks.' })
  assert.equal(comment.body, 'Thanks.')
  assert.ok(comment.html_url.includes('#issuecomment-'))
  const made = fake['create-issue']({ ...at, title: 'Add a search box' })
  assert.equal(made.state, 'open')
  assert.equal(made.body, null)
  const labelled = fake['create-issue']({ ...at, title: 'T', body: 'B', labels: ['bug'] })
  assert.deepEqual(labelled.labels, [{ name: 'bug' }])
})

void test('AC-16: search filters by state, label, author, words and page', () => {
  const numbers = (input) =>
    fake['search-issues']({ type: 'issue', ...input }).items.map(({ number }) => number)
  assert.deepEqual(numbers({}), [7, 8, 9])
  assert.deepEqual(numbers({ state: 'closed' }), [9])
  assert.deepEqual(numbers({ label: 'bug' }), [7])
  assert.deepEqual(numbers({ author: 'kim-example' }), [8])
  assert.deepEqual(numbers({ words: 'Dark Theme' }), [8])
  assert.deepEqual(numbers({ per_page: 2, page: 2 }), [9])
  assert.equal(fake['search-issues']({ type: 'issue', words: 'zebra' }).total_count, 0)
})

void test('AC-16: another repository, an unknown number or a search with no is: qualifier is refused', () => {
  assert.throws(
    () => fake['get-issue']({ owner: 'other', repo: 'widgets', issue_number: 7 }),
    /404/u,
  )
  assert.throws(() => fake['get-issue']({ ...at, issue_number: 70 }), /404/u)
  assert.throws(() => fake['get-pull-request']({ ...at, pull_number: 7 }), /404/u)
  assert.throws(() => fake['add-comment']({ ...at, issue_number: 70, body: 'x' }), /404/u)
  assert.throws(() => fake['create-issue']({ owner: 'x', repo: 'y', title: 'T' }), /404/u)
  assert.throws(() => fake['search-issues']({}), /422/u)
  assert.throws(() => fake['search-issues'](), /422/u)
  assert.equal(
    fake['add-comment']({ ...at, issue_number: 12, body: 'On the pull.' }).body,
    'On the pull.',
  )
})
