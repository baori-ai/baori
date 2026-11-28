import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const repo = fileURLToPath(new URL('..', import.meta.url))
const examples = ['acme-shop', 'lead-follow-up', 'support-triage', 'pilot-brain']

/** A reference to the Momo package folder, its npm name or its workspace entry. */
const momoReference = /packages\/momo\b|@baori\/momo\b/u

/**
 * Tracked files the guard reads. Markdown (design notes, the decision log and READMEs) and the paqad ledger
 * keep the history of the removal, so they are left out; this test file names the pattern and is left out too.
 */
const guarded = (path: string): boolean =>
  !path.endsWith('.md') &&
  !path.startsWith('.paqad/') &&
  !path.startsWith('packages/momo/') &&
  path !== 'test/momo-guard.test.ts'

const trackedFiles = (): string[] =>
  execFileSync('git', ['ls-files', '-z'], { cwd: repo, encoding: 'utf8', maxBuffer: 1 << 26 })
    .split('\0')
    .filter((path) => path !== '' && existsSync(join(repo, path)))

// @obligation AC-79
void test('AC-79: no tracked file names packages/momo or @baori/momo, so the suite runs without the package', () => {
  const hits = trackedFiles()
    .filter(guarded)
    .filter((path) => momoReference.test(readFileSync(join(repo, path), 'utf8')))
  assert.deepEqual(hits, [], `remove the Momo reference from: ${hits.join(', ')}`)
})

// @obligation AC-81
void test('AC-81: every example keeps its Baori app under agents/ and has no app files at its root', () => {
  for (const name of examples) {
    const root = join(repo, 'examples', name)
    assert.ok(
      existsSync(join(root, 'agents', 'baori.config.ts')),
      `${name} has no agents/baori.config.ts`,
    )
    for (const file of ['baori.config.ts', 'package.json', 'tsconfig.json']) {
      assert.equal(existsSync(join(root, file)), false, `${name} still has the old root ${file}`)
    }
  }
})
