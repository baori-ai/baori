import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const readme = readFileSync(new URL('../../../README.md', import.meta.url), 'utf8')
const story = readme.slice(readme.indexOf('## The story'), readme.indexOf('## Run it'))

/** The words of the support desk example, which this story tells in its own words instead. */
const borrowed = [/refund/iu, /acme/iu, /shop/iu, /order/iu, /ticket/iu, /fraud/iu]

/** One step of the story per acceptance, in the order they happen. */
const steps = [
  /^1\. A lead arrives/mu,
  /^2\. The contact is looked up/mu,
  /^3\. A follow-up is drafted/mu,
  /^4\. A person approves the send/mu,
  /^5\. A person approves the note/mu,
  /^6\. The note is saved/mu,
]

void test('AC-29: the README has no refund or other support desk wording', () => {
  for (const word of borrowed) assert.doesNotMatch(readme, word)
})

void test('AC-29: the story has one numbered step per acceptance, in order', () => {
  assert.equal(story.match(/^\d+\. /gmu)?.length, steps.length)
  for (const step of steps) assert.match(story, step)
})

void test('FR-33: the story says the mail send is a stand-in for the coming email connector', () => {
  assert.match(story, /stand-in/u)
  assert.match(story, /email connector/u)
})
