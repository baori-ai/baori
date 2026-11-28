import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { stageContext } from '../src/cli/build/image/image-context.js'

// @obligation AC-10
// @obligation LW-03

const modeOf = (path: string): number => statSync(path).mode & 0o777

void test('AC-10: a context staged under umask 077 holds 0644 files and 0755 folders the guard user can read', () => {
  const previous = process.umask(0o077)
  const root = mkdtempSync(join(tmpdir(), 'baori-modes-'))
  try {
    mkdirSync(join(root, '.baori/plans'), { recursive: true })
    writeFileSync(join(root, '.baori/plans/a.json'), '{}')
    writeFileSync(join(root, '.baori/entries.json'), '{}')
    writeFileSync(join(root, '.baori/store.json'), JSON.stringify({ store: 1, connection: 'main' }))
    const context = stageContext(root)
    try {
      assert.equal(modeOf(context.dir), 0o755)
      assert.equal(modeOf(join(context.dir, '.baori/plans')), 0o755)
      assert.equal(modeOf(join(context.dir, '.baori/plans/a.json')), 0o644)
      assert.equal(modeOf(join(context.dir, '.baori/entries.json')), 0o644)
      assert.equal(modeOf(join(context.dir, '.baori/store.json')), 0o644)
    } finally {
      context.drop()
    }
  } finally {
    process.umask(previous)
    rmSync(root, { recursive: true, force: true })
  }
})
