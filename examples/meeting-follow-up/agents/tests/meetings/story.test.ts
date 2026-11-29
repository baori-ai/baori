import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const readme = readFileSync(new URL('../../../README.md', import.meta.url), 'utf8')
const story = readme.slice(readme.indexOf('## The story'), readme.indexOf('## Run it'))

const borrowed = [/refund/iu, /acme/iu, /hubspot/iu, /ticket/iu, /fraud/iu]

const steps = [
  /^1\. A meeting is held/mu,
  /^2\. The calendar is read/mu,
  /^3\. A follow-up is drafted/mu,
  /^4\. A person approves the email/mu,
  /^5\. A person approves the meeting/mu,
  /^6\. The run ends/mu,
]

// @obligation AC-6
void test('AC-6: the README has no refund or other support desk wording', () => {
  for (const word of borrowed) assert.doesNotMatch(readme, word)
})

// @obligation AC-6
void test('AC-6: the story has one numbered step per stage, in order', () => {
  assert.equal(story.match(/^\d+\. /gmu)?.length, steps.length)
  let at = -1
  for (const step of steps) {
    const found = story.search(step)
    assert.ok(found > at, `${String(step)} is missing or out of order`)
    at = found
  }
})

// @obligation AC-14
void test('AC-14: the story says a draft for a non-attendee stops before any card', () => {
  assert.match(story, /anyone who did not attend/u)
  assert.match(story, /before any approval is asked/u)
})
