import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const needs = [
  'EMAIL_SMOKE_SMTP_HOST',
  'EMAIL_SMOKE_IMAP_HOST',
  'EMAIL_SMOKE_USERNAME',
  'EMAIL_SMOKE_PASSWORD',
  'EMAIL_SMOKE_FROM',
]

/** Why the email smoke does not run, or nothing when it runs. It never names a value. */
export function emailSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the email smoke is off: set BAORI_LIVE_SMOKE=1'
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0 ? `the email smoke did not run: set ${missing.join(', ')}` : undefined
}

/** Whether the smoke may send one message: only with EMAIL_SMOKE_WRITE=1. */
export const smokeSends = (env: Env): boolean => env.EMAIL_SMOKE_WRITE === '1'

void test('AC-38: the email smoke skips with no EMAIL_SMOKE_ env, and says what to set', (t) => {
  assert.match(emailSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  const on = { BAORI_LIVE_SMOKE: '1' }
  assert.match(emailSmokeOff(on) ?? '', new RegExp(`did not run: set ${needs.join(', ')}$`, 'u'))
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(emailSmokeOff({ ...on, ...all }), undefined)
  const reason = emailSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

void test('AC-38: the email smoke sends only with EMAIL_SMOKE_WRITE=1', () => {
  assert.equal(smokeSends({}), false)
  assert.equal(smokeSends({ EMAIL_SMOKE_WRITE: 'yes' }), false)
  assert.equal(smokeSends({ EMAIL_SMOKE_WRITE: '1' }), true)
})

void test('AC-38: with its env set, the email smoke reads one inbox through the guard over TLS', (t) => {
  const reason = emailSmokeOff(process.env)
  if (reason !== undefined) {
    t.diagnostic(reason)
    return
  }
  const runtime = join(import.meta.dirname, '..', 'runtime')
  const run = spawnSync(
    'go',
    ['test', '-count=1', '-tags=livesmoke', '-run', 'TestEmailSmoke', './internal/connector/mail/'],
    {
      cwd: runtime,
      encoding: 'utf8',
    },
  )
  assert.equal(run.status, 0, run.stdout + run.stderr)
})
