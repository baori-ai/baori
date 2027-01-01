// @obligation AC-27
// @obligation AC-28
// The trackers of the Egret asks build: the progress rows and the ticked build list.
import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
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

const launch = progress.slice(
  progress.indexOf('## Before launch, parts D and G of the launch list'),
)
const part = (heading: string): string => {
  const rest = launch.slice(launch.indexOf(`### ${heading}`))
  const end = rest.indexOf('\n### ', 1)
  return end < 0 ? rest : rest.slice(0, end)
}

void test('AC-153: the tracker holds steps S68 to S71, each with a proof that exists', () => {
  for (const step of ['S68', 'S69', 'S70', 'S71']) {
    const row = part('Steps added while building')
      .split('\n')
      .find((line) => line.startsWith(`| ${step} `))
    const files = [...(row ?? '').matchAll(/`([^`]+\.(?:go|ts))`/gu)].map((found) => found[1])
    assert.ok(files.length > 0, `${step} names no proof`)
    for (const file of files)
      assert.ok(existsSync(join(repo, String(file))), `${step}: ${String(file)}`)
  }
})

void test('AC-153: every open item is in the tracker and is not ticked, and the known gaps are named', () => {
  const lines = launch.split('\n')
  for (const open of [
    'Placements, data rules and connection mappings',
    "Momo's private repository",
    'TD-01M900MJ1QWP727Z6F0V1YG72J',
    '`contract-v1.0.0-rc.5`',
    'The real AWS numbers',
    'L1, a smoke run',
    'The test plan with a real coding agent',
    'S14 on x86_64',
    'S2, the five template runs',
    'The dependency pull requests 153 and 154',
    'One real AWS install',
    'The security wording',
  ])
    assert.ok(
      lines.some((line) => line.startsWith(`- [ ] ${open}`)),
      open,
    )
  assert.match(rowOf('| S14 '), /not run on x86_64/)
  const gaps = part('Known gaps')
  for (const gap of [
    'waits up to 60 seconds',
    'tells no team',
    'leaves the run parked',
    'live mode',
  ])
    assert.ok(gaps.includes(gap), gap)
})

void test('AC-153: the time of the CI jobs is ticked and names the run that proved it', () => {
  const lines = launch
    .split('\n')
    .filter((line) => /^- \[.\] Every CI job within 8 minutes/u.test(line))
  assert.equal(lines.length, 1)
  assert.match(lines[0] ?? '', /^- \[x\] .*Checks run \d+ .*passed in full/u)
})

void test('AC-153: each line of the owner says what it needs, and item 11 stays unticked', () => {
  const rows = part('What only the owner can do')
    .split('\n')
    .filter((line) => line.startsWith('| '))
    .slice(2)
  assert.ok(rows.length >= 15)
  for (const row of rows) assert.ok((row.split('|')[2]?.trim().length ?? 0) > 15, row)
  assert.match(read('docs/egret-asks-build-list.md'), /- \[ \] \*\*11\. /)
})
