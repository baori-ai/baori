// @obligation AC-34
// @obligation AC-907
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  ensureIgnored,
  ignoreLines,
  keepLines,
  pinnedIgnoredNotice,
} from '../src/cli/build/gitignore.js'
import { createProject } from '../src/create/create.js'
import { draft, scratch, seams } from './create/create-support.js'

const ignored = (cwd: string, path: string): boolean =>
  spawnSync('git', ['-c', 'core.excludesFile=', 'check-ignore', '-q', path], { cwd }).status === 0

void test('AC-34: the keep lines of gitignore.ts keep .baori/set-aside and .baori/config/', () => {
  assert.ok(keepLines.includes('!.baori/set-aside'))
  assert.ok(keepLines.includes('!.baori/config/'))
})

void test('AC-34: in a project made by baori create, git keeps set-aside and config/ and ignores the rest of .baori', async () => {
  const dir = scratch()
  try {
    await createProject(dir.root, draft as never, seams())
    const app = join(dir.root, 'agents')
    spawnSync('git', ['init', '-q'], { cwd: dir.root })
    const text = readFileSync(join(app, '.gitignore'), 'utf8')
    for (const line of keepLines)
      assert.match(text, new RegExp(`^${line.replace(/[.*/]/g, '\\$&')}$`, 'm'))
    for (const kept of ['.baori/set-aside', '.baori/config/environments.json'])
      assert.equal(ignored(app, kept), false, kept)
    for (const left of [
      '.baori/config.d.ts',
      '.baori/cases/C-1.yaml',
      '.baori/receipts/r.json',
      '.baori/ship/1/x',
      '.baori/state.json',
    ])
      assert.equal(ignored(app, left), true, left)
  } finally {
    dir.drop()
  }
})

void test('AC-34: the build adds the two new keep lines to an older project once', () => {
  const dir = scratch()
  try {
    const file = join(dir.root, '.gitignore')
    writeFileSync(file, '.baori/*\n!.baori/pinned/\nstorage/\n')
    ensureIgnored(dir.root)
    ensureIgnored(dir.root)
    const text = readFileSync(file, 'utf8')
    assert.equal(text.match(/^!\.baori\/set-aside$/gm)?.length, 1)
    assert.equal(text.match(/^!\.baori\/config\/$/gm)?.length, 1)
  } finally {
    dir.drop()
  }
})

void test('AC-907: the gitignore notice says these N lines, with N the lines it prints', () => {
  const dir = scratch()
  try {
    writeFileSync(join(dir.root, '.gitignore'), '.baori/\n')
    const notice = pinnedIgnoredNotice(dir.root)
    const printed = notice.slice(1)
    assert.equal(printed.length, ignoreLines.length)
    assert.match(notice[0] ?? '', new RegExp(`these ${String(printed.length)} lines:`))
  } finally {
    dir.drop()
  }
})
