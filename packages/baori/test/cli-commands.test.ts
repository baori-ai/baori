import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const main = readFileSync(join(import.meta.dirname, '..', 'src', 'cli', 'main.ts'), 'utf8')

/** The text of one row of the command table, from its name to the next row. */
const rowOf = (name: string): string => {
  const start = main.indexOf(`['${name}',`)
  assert.ok(start >= 0, `no row for ${name}`)
  const end = main.indexOf('\n  [', start + 1)
  return main.slice(start, end < 0 ? undefined : end)
}

// @obligation AC-81
void test('AC-81: release is served by the module under src/cli/release', () => {
  assert.match(main, /from '\.\/release\/release-command\.js'/u)
  assert.ok(
    existsSync(join(import.meta.dirname, '..', 'src', 'cli', 'release', 'release-command.ts')),
  )
  assert.match(
    rowOf('release'),
    /releaseCommand\(releaseFlagsOf\(rest\), io, released\(seams, io\)\)/u,
  )
})

// @obligation UE-08
// @obligation AC-13
void test('UE-08: ship is not in the command table, deploy is unchanged and rollback is registered', () => {
  assert.ok(!main.includes("['ship',"))
  assert.ok(!main.includes('ship/ship-command'))
  assert.match(main, /from '\.\/rollback\/rollback-command\.js'/u)
  assert.match(rowOf('rollback'), /rollbackCommand\(rest, io, seams\)/u)
  assert.equal(
    rowOf('deploy').replace(/\s+/gu, ' ').trim().replace(/,$/u, ''),
    "['deploy', (rest, io, seams) => deployCommand(deployFlagsOf(rest), io, seams)]",
  )
})
