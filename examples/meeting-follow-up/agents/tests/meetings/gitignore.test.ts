import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const example = fileURLToPath(new URL('../../../', import.meta.url))

// @obligation AC-6
void test('AC-6: the example .gitignore keeps the set-aside marker and the config folder tracked', () => {
  for (const path of ['agents/.baori/set-aside', 'agents/.baori/config/environments.yaml']) {
    const check = spawnSync('git', ['check-ignore', '--no-index', '-q', path], {
      cwd: example,
      encoding: 'utf8',
    })
    assert.equal(check.status, 1, `${path} must not be ignored`)
  }
  for (const path of ['agents/.baori/plans/meeting-follow-up.json', 'agents/storage/baori.db']) {
    const check = spawnSync('git', ['check-ignore', '--no-index', '-q', path], { cwd: example })
    assert.equal(check.status, 0, `${path} stays ignored`)
  }
})
