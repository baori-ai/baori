import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const git = (...args: string[]): string =>
  execFileSync('git', args, { cwd: repo, encoding: 'utf8' })

// @obligation AC-108
void test('AC-108: the build never overwrote docs/progress.md or docs/decisions-during-build.md', () => {
  const base = git('merge-base', 'HEAD', 'main').trim()
  for (const file of ['docs/progress.md', 'docs/decisions-during-build.md']) {
    assert.ok(existsSync(join(repo, file)), file)
    const counted = git('diff', '--numstat', base, '--', file).trim()
    const removed = Number(counted.split('\t')[1] ?? '0')
    assert.equal(removed, 0, `${file} lost ${String(removed)} lines`)
  }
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
