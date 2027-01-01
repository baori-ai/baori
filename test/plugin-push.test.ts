// @obligation AC-122
import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { bareRepository, folderOf, gitIn } from './publish/repository.js'

interface Push {
  tree: string
  remote: string
  version: string
  token?: string
  dryRun?: boolean
}
const at = '../scripts/publish/plugin.mjs'
const { pushPlugin, syncProblem } = (await import(at)) as {
  pushPlugin: (push: Push) => string
  syncProblem: (check: { remote: string; version: string }) => string | undefined
}
const scratch = mkdtempSync(join(tmpdir(), 'plugin-push-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const files = {
  'plugin.json': '{"name":"baori"}',
  'skills/a/SKILL.md': 'a',
  '.gitignore': 'dist\n',
}
const headOf = (remote: string): string => gitIn(remote, 'rev-parse', 'main')

void test('AC-122: an empty repository gets one commit and its tag, with ignored files too', () => {
  const remote = bareRepository(scratch)
  const tree = folderOf(scratch, { ...files, 'dist/x.js': 'x' })
  assert.match(syncProblem({ remote, version: '0.1.2' }) ?? '', /it is empty/u)
  assert.equal(pushPlugin({ tree, remote, version: '0.1.2' }), 'pushed')
  assert.equal(gitIn(remote, 'log', '--format=%s %an', 'main'), 'baori v0.1.2 github-actions[bot]')
  assert.equal(gitIn(remote, 'rev-parse', 'v0.1.2^{commit}'), headOf(remote))
  assert.deepEqual(gitIn(remote, 'ls-tree', '-r', '--name-only', 'main').split('\n'), [
    '.gitignore',
    'dist/x.js',
    'plugin.json',
    'skills/a/SKILL.md',
  ])
  assert.equal(syncProblem({ remote, version: '0.1.2' }), undefined)
})

void test('AC-122: a repository in step is left as it is, with a token or with none', () => {
  const remote = bareRepository(scratch, [{ files, tag: 'v0.1.2' }])
  const before = headOf(remote)
  const push = { tree: folderOf(scratch, files), remote, version: '0.1.2' }
  assert.equal(pushPlugin(push), 'unchanged')
  assert.equal(pushPlugin({ ...push, token: 'fake-token' }), 'unchanged')
  assert.equal(headOf(remote), before)
  assert.equal(syncProblem({ remote, version: '0.1.2' }), undefined)
})

void test('AC-122: a repository that is behind fails the sync check until the new version is pushed', () => {
  const remote = bareRepository(scratch, [{ files: { ...files, 'old.md': 'old' }, tag: 'v0.1.1' }])
  assert.equal(syncProblem({ remote, version: '0.1.2' }), 'it has no v0.1.2, so it is behind')
  const push = { tree: folderOf(scratch, files), remote, version: '0.1.2' }
  assert.equal(pushPlugin({ ...push, dryRun: true }), 'would push')
  assert.equal(gitIn(remote, 'tag', '--list'), 'v0.1.1', 'a dry run changes nothing')
  assert.equal(pushPlugin(push), 'pushed')
  assert.equal(gitIn(remote, 'rev-list', '--count', 'main'), '2', 'the history stays')
  assert.doesNotMatch(gitIn(remote, 'ls-tree', '-r', '--name-only', 'main'), /old\.md/u)
  assert.equal(syncProblem({ remote, version: '0.1.2' }), undefined)
})

void test('AC-122: a tag with another tree is refused and nothing moves, and so is an older version', () => {
  const remote = bareRepository(scratch, [{ files, tag: 'v0.1.2' }])
  const before = headOf(remote)
  const tree = folderOf(scratch, { ...files, 'plugin.json': '{"name":"other"}' })
  assert.throws(() => pushPlugin({ tree, remote, version: '0.1.2' }), /release a new version/u)
  assert.throws(
    () => pushPlugin({ tree, remote, version: '0.1.1' }),
    /at v0\.1\.2, which is newer/u,
  )
  assert.equal(headOf(remote), before)
  assert.equal(gitIn(remote, 'tag', '--list'), 'v0.1.2')
})

void test('AC-122: a change somebody made on main after the release fails the sync check', () => {
  const remote = bareRepository(scratch, [
    { files, tag: 'v0.1.2' },
    { files: { 'by-hand.md': 'x' } },
  ])
  assert.equal(syncProblem({ remote, version: '0.1.2' }), 'its main is not v0.1.2')
})

void test('AC-122: a push the repository refuses leaves neither the commit nor the tag', () => {
  const remote = bareRepository(scratch, [{ files, tag: 'v0.1.1' }])
  const before = headOf(remote)
  const hook = '#!/bin/sh\ncase $1 in refs/tags/*) echo no new tags; exit 1;; esac\n'
  writeFileSync(join(remote, 'hooks/update'), hook, { mode: 0o755 })
  assert.throws(
    () => pushPlugin({ tree: folderOf(scratch, files), remote, version: '0.1.2' }),
    /git push failed/u,
  )
  assert.equal(headOf(remote), before)
})
