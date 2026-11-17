import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

/** Why the MySQL smoke does not run, or nothing when it runs. It never names a value. */
export function mysqlSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the MySQL smoke is off: set BAORI_LIVE_SMOKE=1'
  return (env.MYSQL_TEST_DSN ?? '') === ''
    ? 'the MySQL smoke did not run: set MYSQL_TEST_DSN'
    : undefined
}

void test('AC-38: the MySQL smoke is off with no env, and says what to set', (t) => {
  assert.match(mysqlSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  assert.match(mysqlSmokeOff({ BAORI_LIVE_SMOKE: '1' }) ?? '', /did not run: set MYSQL_TEST_DSN$/u)
  assert.equal(mysqlSmokeOff({ BAORI_LIVE_SMOKE: '1', MYSQL_TEST_DSN: 'x' }), undefined)
  const reason = mysqlSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (mysqlSmokeOff(process.env) === undefined)
  void test('AC-38: with its env set, the real-server MySQL proofs pass through the fence', () => {
    const run = spawnSync(
      'go',
      ['test', '-count=1', '-run', 'AC38', './internal/connector/statements/'],
      { cwd: join(import.meta.dirname, '..', 'runtime'), encoding: 'utf8' },
    )
    assert.equal(run.status, 0, run.stdout + run.stderr)
  })
