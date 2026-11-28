import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const entry = readFileSync(
  join(repo, 'docs/instructions/tech-debt/TD-01M7NE1A7PSNM8FAFVSKRX0P5G.md'),
  'utf8',
)

// @obligation SD-11
// @obligation AC-34
void test('AC-34: the output delivery entry stays open and carries the ruled design for its own spec', () => {
  assert.match(entry, /^status: "open"$/m)
  for (const part of [/https/i, /HMAC-SHA256/, /delivery id/i, /outbox/i, /decisions:1777/])
    assert.match(entry, part)
})

// @obligation AC-36
void test('AC-36: the wait for a run answer is unchanged, so polling after 202 stays the contract', () => {
  const base = execFileSync('git', ['merge-base', 'HEAD', 'main'], {
    cwd: repo,
    encoding: 'utf8',
  }).trim()
  const changed = execFileSync(
    'git',
    ['diff', '--name-only', base, '--', 'runtime/internal/entrywait'],
    {
      cwd: repo,
      encoding: 'utf8',
    },
  ).trim()
  assert.equal(changed, '')
})
