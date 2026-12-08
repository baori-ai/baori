// @obligation AC-27
// @obligation AC-28
// The trackers of the Egret asks build: the progress rows and the ticked build list.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (file: string): string => readFileSync(join(repo, file), 'utf8')
const progress = read('docs/progress.md')
const rowOf = (start: string): string =>
  progress.split('\n').find((line) => line.startsWith(start)) ?? ''

void test('AC-27 the I35 row says Momo is in the private repository Eliyce/momo', () => {
  const row = rowOf('| I35 ')
  assert.match(row, /Eliyce\/momo/)
  assert.match(row, /history rewrite/)
  assert.match(row, /AF-D151/)
})

void test('AC-27 the external row says Momo is in the private repository Eliyce/momo', () => {
  const row = rowOf("| Momo's private repository")
  assert.match(row, /Eliyce\/momo/)
  assert.doesNotMatch(row, /Not started/)
})

void test('AC-28 progress records items 1 to 10, the Go table parity and the 3.5 ruling', () => {
  const text = progress.split('\n## ').find((s) => s.includes('01M9BD4ZR4N0XEXZV89D5YHNS5')) ?? ''
  for (let n = 1; n <= 10; n += 1)
    assert.ok(text.includes(`| ${String(n)}. `), `item ${String(n)} missing`)
  assert.match(text, /table_parity_test\.go/)
  assert.match(text, /chief ruling 1/i)
  assert.match(progress, /Go `Names\(\)` \(built/)
})

void test('AC-28 the build list ticks items 1 to 10 and leaves item 11', () => {
  const list = read('docs/egret-asks-build-list.md')
  for (let n = 1; n <= 10; n += 1)
    assert.match(list, new RegExp(`- \\[x\\] \\*\\*${String(n)}\\. `))
  assert.match(list, /- \[ \] \*\*11\. /)
})
