import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Tracker condition of change 01M8PZ3BGC43F2XEMK2R9G2X7E (Ask the Handbook, the
// fifth L3 example). It checks what is present, so it holds after a merge.

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')

// @obligation AC-28
void test('the L3 row names five examples and the library note', () => {
  const row = read('docs/launch-scope.md')
    .split('\n')
    .find((line) => line.startsWith('| L3 '))
  assert.ok(row !== undefined, 'the launch scope has no L3 row')
  assert.match(row, /\| Five example agents to copy/u)
  assert.ok(row.includes('`examples/ask-the-handbook`'))
  assert.match(row, /L3 names five examples/u)
  assert.match(row, /A library is readable by everyone who can ask/u)

  const progress = read('docs/progress.md')
  assert.match(progress, /^\| L3 +\| Five example agents to copy/mu)

  const plan = read('docs/real-agent-test-plan.md')
  assert.match(plan, /\*\*H1 to H8: built locally on fakes\*\*/u)
  assert.match(plan, /everyone who can ask may read/u)
  assert.match(plan, /per-asker access is later work/iu)
})
