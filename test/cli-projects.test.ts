import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

const repo = fileURLToPath(new URL('..', import.meta.url))
const nearby = fileURLToPath(new URL('./__fixtures__/', import.meta.url))
const leftovers = (): string[] => readdirSync(nearby).filter((name) => name.startsWith('tmp-'))

void test('a project copy a test never drops is removed when the test process exits', () => {
  const before = leftovers()
  const script =
    "import { repoProject } from './test/cli-projects.ts'\n" +
    'process.stdout.write(repoProject().root)\n'
  const ran = spawnSync(
    process.execPath,
    ['--import', 'tsx', '--input-type=module', '-e', script],
    {
      cwd: repo,
      encoding: 'utf8',
    },
  )
  assert.equal(ran.status, 0, ran.stderr)
  assert.ok(ran.stdout.includes('tmp-'), ran.stdout)
  assert.equal(existsSync(ran.stdout), false)
  assert.deepEqual(leftovers(), before)
})
