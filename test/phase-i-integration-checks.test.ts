import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: repo, encoding: 'utf8' })

const rowIds = (text: string): string[] =>
  [...text.matchAll(/^\| ([A-Z][\w.()]*) +\|/gm)].map((found) => found[1] ?? '')

// A tracker update may change a row's status, but it never drops a row.
// @obligation AC-108
void test('AC-108: the build never overwrote docs/progress.md or docs/decisions-during-build.md', () => {
  const base = ['origin/main', 'main']
    .map((ref) => spawnSync('git', ['merge-base', 'HEAD', ref], { cwd: repo, encoding: 'utf8' }))
    .find((ran) => ran.status === 0)
    ?.stdout.trim()
  assert.ok(base !== undefined && base !== '', 'HEAD has no merge base with origin/main or main')
  const decisions = 'docs/decisions-during-build.md'
  assert.ok(existsSync(join(repo, decisions)), decisions)
  const counted = git('diff', '--numstat', base, '--', decisions).trim()
  const removed = Number(counted.split('\t')[1] ?? '0')
  assert.equal(removed, 0, `${decisions} lost ${String(removed)} lines`)
  const now = readFileSync(join(repo, 'docs/progress.md'), 'utf8')
  const kept = new Set(rowIds(now))
  const lost = rowIds(git('show', `${base}:docs/progress.md`)).filter((id) => !kept.has(id))
  assert.deepEqual(lost, [], 'docs/progress.md lost tracker rows')
})

// @obligation AC-80
void test('AC-80: with Momo removed, no workspace, reference or lock entry names it', () => {
  assert.equal(existsSync(join(repo, 'packages', 'momo')), false)
  const root = JSON.parse(readFileSync(join(repo, 'package.json'), 'utf8')) as {
    workspaces: string[]
  }
  assert.ok(root.workspaces.every((one) => !one.includes('momo')))
  assert.doesNotMatch(
    readFileSync(join(repo, 'package-lock.json'), 'utf8'),
    /@baori\/momo|packages\/momo/u,
  )
  assert.doesNotMatch(readFileSync(join(repo, 'tsconfig.json'), 'utf8'), /packages\/momo/u)
})
