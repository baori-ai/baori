import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdirSync, mkdtempSync, rmSync, symlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { bin, repo } from './cli-harness.js'

type Env = Readonly<Record<string, string | undefined>>

const demo = join(repo, 'examples/acme-shop/tests/support/fixtures/calendar')
const scope = join(demo, 'node_modules/@acme-shop')
const runtime = join(repo, 'runtime')
const needs = ['CALENDAR_CLIENT_ID', 'CALENDAR_CLIENT_SECRET', 'CALENDAR_REFRESH_TOKEN']

/** Why the calendar smoke does not run, or nothing when it runs. It never names a value. */
function calendarSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the calendar smoke is off: set BAORI_LIVE_SMOKE=1'
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0
    ? `the calendar smoke did not run: set ${missing.join(', ')}`
    : undefined
}

void test('AC-56: the real calendar smoke is skipped with its env absent, and says what to set', (t) => {
  assert.match(calendarSmokeOff({}) ?? '', /set BAORI_LIVE_SMOKE=1$/u)
  assert.match(calendarSmokeOff({ BAORI_LIVE_SMOKE: '1' }) ?? '', /set CALENDAR_CLIENT_ID, /u)
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(calendarSmokeOff({ BAORI_LIVE_SMOKE: '1', ...all }), undefined)
  const reason = calendarSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (calendarSmokeOff(process.env) === undefined)
  void test('AC-8: the calendar demo reads a real calendar once, as one signed-in end user', () => {
    rmSync(join(demo, 'node_modules'), { recursive: true, force: true })
    mkdirSync(scope, { recursive: true })
    symlinkSync('../../connector', join(scope, 'baori-connector-calendar'))
    const built = spawnSync(process.execPath, [bin, 'build'], { cwd: demo, encoding: 'utf8' })
    assert.equal(built.status, 0, built.stderr)
    const build = join(demo, '.baori')
    const env: NodeJS.ProcessEnv = { ...process.env }
    env.BAORI_MEMORY_KEY ??= randomBytes(32).toString('hex')
    const store = join(mkdtempSync(join(tmpdir(), 'baori-calendar-')), 'baori.db')
    const files = [
      '--store-config',
      join(build, 'none.json'),
      '--connections',
      join(build, 'connections.json'),
    ]
    const keep = [
      '--connection',
      'calendar',
      '--actor',
      'ann',
      '--token-env',
      'CALENDAR_REFRESH_TOKEN',
    ]
    execFileSync(
      'go',
      ['run', './cmd/guard', 'store', 'sign-in', 'keep', '--store', store, ...files, ...keep],
      {
        cwd: runtime,
        env,
        stdio: 'ignore',
      },
    )
    const smoke = {
      ...env,
      BAORI_SMOKE_BUILD: build,
      BAORI_SMOKE_STORE: store,
      BAORI_SMOKE_TOOL: 'calendar/list-events',
      BAORI_SMOKE_INPUT: '{}',
      BAORI_SMOKE_ACTOR: 'ann',
    }
    const args = [
      'test',
      '-count=1',
      '-tags',
      'livesmoke',
      '-run',
      '^TestLiveSmoke',
      './internal/connector/',
    ]
    execFileSync('go', args, { cwd: runtime, env: smoke, stdio: 'inherit' })
  })
