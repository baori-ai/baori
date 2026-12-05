import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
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
// Logged under NFR-8: change 01M8H38H04P9R43F3F1S7BHCNW built the ruled design, so the entry is now closed.
void test('AC-34: the output delivery entry is closed by change 01M8H38H04P9R43F3F1S7BHCNW and carries the ruled design', () => {
  assert.match(entry, /^status: "closed"$/m)
  for (const part of [/https/i, /HMAC-SHA256/, /delivery id/i, /outbox/i, /decisions:1777/])
    assert.match(entry, part)
})

// @obligation AC-36
void test('AC-36: the wait for a run answer is unchanged, so polling after 202 stays the contract', () => {
  const base = ['origin/main', 'main']
    .map((ref) => spawnSync('git', ['merge-base', 'HEAD', ref], { cwd: repo, encoding: 'utf8' }))
    .find((ran) => ran.status === 0)
    ?.stdout.trim()
  assert.ok(base !== undefined && base !== '', 'HEAD has no merge base with origin/main or main')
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
