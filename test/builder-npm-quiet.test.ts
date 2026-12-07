// @obligation AC-8
// The sandboxed server build asks the registry only for what the lockfile names: npm's own version check is off.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const builder = readFileSync(join(import.meta.dirname, '..', 'docker/runtime/builder.mjs'), 'utf8')

void test('AC-8: the build runs npm ci with no audit, no fund and no update check', () => {
  const call = /step\('npm', \[([^\]]*)\]\)/u.exec(builder)
  assert.ok(call !== null, 'builder.mjs runs npm through step')
  const args = (call[1] ?? '').split(',').map((one) => one.trim().replace(/^'|'$/gu, ''))
  assert.deepEqual(args, ['ci', '--no-audit', '--no-fund', '--no-update-notifier'])
})
