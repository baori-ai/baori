import assert from 'node:assert/strict'
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkRelease } from '@baori/contract'
import { digestOf } from '@baori/contract/signing'

import { runRelease } from '../src/release/run-release.js'
import { git } from './release/release-support.js'
import { runIn, scratchProject } from './release/release-projects.js'

// @obligation AC-44
void test('AC-44: a second release with identical inputs names the existing folder and writes no folder n+1', async () => {
  const scratch = scratchProject()
  try {
    const said: string[] = []
    const first = await runRelease(runIn(scratch))
    const later = () => new Date('2026-11-27T08:00:00.000Z')
    const again = await runRelease(runIn(scratch, { clock: later, say: (line) => said.push(line) }))
    assert.equal(again.written, false)
    assert.equal(again.folder, first.folder)
    assert.equal(again.digest, first.digest)
    assert.equal(again.digest, digestOf(readFileSync(join(first.folder, 'release.json'))))
    assert.deepEqual(said, [`Release 1 already holds these inputs: ${first.folder}`])
    assert.deepEqual(readdirSync(join(scratch.root, '.baori/ship')), ['1'])
  } finally {
    scratch.drop()
  }
})

// @obligation AC-44
void test('AC-44: a release with changed inputs takes the next number and names the one before it', async () => {
  const scratch = scratchProject()
  try {
    const first = await runRelease(runIn(scratch))
    writeFileSync(join(scratch.root, 'notes.md'), 'made-up change\n')
    git(scratch.root, 'add', '-A')
    git(scratch.root, 'commit', '-q', '-m', 'made-up change')
    const second = await runRelease(runIn(scratch))
    assert.equal(second.sequence, 2)
    const release = checkRelease(
      JSON.parse(readFileSync(join(second.folder, 'release.json'), 'utf8')),
    )
    assert.ok(release.ok)
    assert.equal(release.value.previous, first.digest)
    assert.deepEqual(release.value.source.authors, { persons: [], unmatched: 1 })
  } finally {
    scratch.drop()
  }
})
