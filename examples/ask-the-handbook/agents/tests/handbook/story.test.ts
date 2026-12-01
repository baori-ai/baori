import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const readme = readFileSync(new URL('../../../README.md', import.meta.url), 'utf8')
const story = readme.slice(readme.indexOf('## The story'), readme.indexOf('## Who can read what'))

/** One step of the story, from the question arriving to the next sync, in order. */
const steps = [
  /^1\. A question arrives/mu,
  /^2\. The handbook is searched/mu,
  /^3\. A question nothing covers goes to a person/mu,
  /^4\. The answer is written from the passages only/mu,
  /^5\. The run ends with the answer/mu,
  /^6\. A sync of the library/mu,
]

void test('the story has one numbered step from the question to the next sync, in order', () => {
  assert.equal(story.match(/^\d+\. /gmu)?.length, steps.length)
  let from = 0
  for (const step of steps) {
    const at = story.slice(from).search(step)
    assert.ok(at >= 0, String(step))
    from += at
  }
})

void test('the README says owners pick a library everyone who can ask may read', () => {
  assert.match(readme, /Pick a library that everyone who can ask may read/u)
  assert.match(readme, /Per-asker access is later work/u)
})
