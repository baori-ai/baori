import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import { checkEvent, explain } from '../src/index.js'

const example = (): Record<string, unknown> =>
  JSON.parse(
    readFileSync(new URL('../examples/evals/eval-scored.json', import.meta.url), 'utf8'),
  ) as Record<string, unknown>

void test('AC-34: eval.scored carries an eval name, its score and its threshold', () => {
  const result = checkEvent(example())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  for (const value of [
    { name: 'reply-tone', score: 0.9 },
    { name: 'Reply Tone', score: 0.9, threshold: 0.8 },
    { name: 'reply-tone', score: 'high', threshold: 0.8 },
    { name: 'reply-tone', score: 0.9, threshold: 0.8, prompt: 'leaked' },
  ])
    assert.equal(checkEvent({ ...example(), value }).ok, false, JSON.stringify(value))
})
