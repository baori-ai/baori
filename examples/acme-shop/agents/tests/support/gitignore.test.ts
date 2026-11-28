import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const example = fileURLToPath(new URL('../../../', import.meta.url))

void test('AC-75: the example .gitignore keeps the set-aside marker and the config folder tracked', () => {
  for (const path of ['agents/.baori/set-aside', 'agents/.baori/config/environments.yaml']) {
    const check = spawnSync('git', ['check-ignore', '--no-index', '-q', path], {
      cwd: example,
      encoding: 'utf8',
    })
    assert.equal(check.status, 1, `${path} must not be ignored`)
  }
  assert.equal(
    spawnSync('git', ['check-ignore', '--no-index', '-q', 'agents/.baori/cases/c.json'], {
      cwd: example,
    }).status,
    0,
    'cases stay ignored',
  )
})
