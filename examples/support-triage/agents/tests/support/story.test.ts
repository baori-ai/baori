import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const readme = readFileSync(new URL('../../../README.md', import.meta.url), 'utf8')
const story = readme.slice(readme.indexOf('## The story'), readme.indexOf('## Run it'))

/** The words of the refund story Acme Shop keeps, which this desk does not borrow. */
const borrowed = [/refund/iu, /acme/iu, /fraud/iu, /payment/iu, /lead/iu]

/** One step of the story, from the Zendesk ticket arriving to the triaged result, in order. */
const steps = [
  /^1\. A Zendesk ticket arrives/mu,
  /^2\. The notebook is read/mu,
  /^3\. The bookshelf is searched/mu,
  /^4\. The order is looked up/mu,
  /^5\. A customer who writes again about the same order is put first/mu,
  /^6\. A question the bookshelf cannot answer goes to a person/mu,
  /^7\. The reply is drafted from the passages/mu,
  /^8\. The notebook is written/mu,
  /^9\. The ticket is triaged/mu,
]

void test('AC-55: the story has one numbered step from the Zendesk ticket to the triaged result, in order', () => {
  assert.equal(story.match(/^\d+\. /gmu)?.length, steps.length)
  let from = 0
  for (const step of steps) {
    const at = story.slice(from).search(step)
    assert.ok(at >= 0, String(step))
    from += at
  }
})

void test('AC-55: the story names the notebook and the bookshelf the living view shows', () => {
  assert.match(readme, /the living view shows both/u)
  assert.match(story, /CustomerNotes/u)
  assert.match(story, /Policies/u)
})

void test('AC-55: the README tells its own story, with none of the refund wording', () => {
  for (const word of borrowed) assert.doesNotMatch(readme, word)
})
