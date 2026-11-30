import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkKeys, explain } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (name: string): unknown =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'keys', name), 'utf8'))

// @obligation AC-1
void test('a keys file holding personal-data validates and an unknown word fails', () => {
  const passing = checkKeys(example('personal-data.json'))
  assert.ok(passing.ok, passing.ok ? '' : explain(passing.problems))
  const failing = checkKeys(example('personal-date.fail.json'))
  assert.ok(!failing.ok, 'a keys file holding personal-date passed')
  assert.match(explain(failing.problems), /permissions/u)
})
