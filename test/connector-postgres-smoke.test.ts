import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const needs = ['POSTGRES_SMOKE_URL', 'POSTGRES_SMOKE_HOST', 'POSTGRES_SMOKE_PORT']

/** Why the Postgres smoke does not run, or nothing when it runs. It never names a value. */
export function postgresSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the Postgres smoke is off: set BAORI_LIVE_SMOKE=1'
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0
    ? `the Postgres smoke did not run: set ${missing.join(', ')}`
    : undefined
}

void test('AC-54: the Postgres smoke skips with no POSTGRES_SMOKE_ env, and says what to set', (t) => {
  assert.match(postgresSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  const on = { BAORI_LIVE_SMOKE: '1' }
  assert.match(postgresSmokeOff(on) ?? '', new RegExp(`did not run: set ${needs.join(', ')}$`, 'u'))
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(postgresSmokeOff({ ...on, ...all }), undefined)
  const reason = postgresSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

void test('AC-54: with its env set, the Postgres smoke runs one declared read statement through the fence', (t) => {
  const reason = postgresSmokeOff(process.env)
  if (reason !== undefined) {
    t.diagnostic(reason)
    return
  }
  const runtime = join(import.meta.dirname, '..', 'runtime')
  const run = spawnSync(
    'go',
    [
      'test',
      '-count=1',
      '-tags=livesmoke',
      '-run',
      'TestPostgresSmoke',
      './internal/connector/statements/',
    ],
    { cwd: runtime, encoding: 'utf8' },
  )
  assert.equal(run.status, 0, run.stdout + run.stderr)
})
