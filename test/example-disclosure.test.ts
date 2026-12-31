import assert from 'node:assert/strict'
import { globSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

const hides = /\bnever\b[^.]*\b(?:program|AI|robot|machine|bot|automated)\b/iu

void test('AC-132: no example tells its model to hide that a program wrote the message', () => {
  assert.match('Never mention that a program wrote the reply.', hides)
  const files = globSync('examples/*/agents/app/**/*.md')
  assert.ok(files.some((file) => file.endsWith('writing-refund-replies/SKILL.md')))
  assert.deepEqual(
    files.filter((file) => hides.test(readFileSync(file, 'utf8'))),
    [],
  )
})
