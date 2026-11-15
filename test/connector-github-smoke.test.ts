import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const api = 'https://api.github.com'
const needs = ['GITHUB_SMOKE_TOKEN', 'GITHUB_SMOKE_REPOSITORY']

/** Why the GitHub smoke does not run, or nothing when it runs. It never names a value. */
export function gitHubSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the GitHub smoke is off: set BAORI_LIVE_SMOKE=1'
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0 ? `the GitHub smoke did not run: set ${missing.join(', ')}` : undefined
}

/** Whether the smoke may write one comment: only with GITHUB_SMOKE_WRITE=1 and an issue number. */
export const smokeWrites = (env: Env): boolean =>
  env.GITHUB_SMOKE_WRITE === '1' && /^[1-9][0-9]*$/u.test(env.GITHUB_SMOKE_ISSUE ?? '')

void test('AC-25: the GitHub smoke skips with no GITHUB_SMOKE_ env, and says what to set', (t) => {
  assert.match(gitHubSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  const on = { BAORI_LIVE_SMOKE: '1' }
  assert.match(
    gitHubSmokeOff(on) ?? '',
    /did not run: set GITHUB_SMOKE_TOKEN, GITHUB_SMOKE_REPOSITORY$/u,
  )
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(gitHubSmokeOff({ ...on, ...all }), undefined)
  const reason = gitHubSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

void test('AC-25: the GitHub smoke writes only with GITHUB_SMOKE_WRITE=1 and never revokes', () => {
  const all = { ...Object.fromEntries(needs.map((name) => [name, 'x'])), BAORI_LIVE_SMOKE: '1' }
  const issue = { GITHUB_SMOKE_ISSUE: '7' }
  assert.equal(smokeWrites({ ...all, ...issue }), false)
  assert.equal(smokeWrites({ ...all, ...issue, GITHUB_SMOKE_WRITE: 'yes' }), false)
  assert.equal(smokeWrites({ ...all, GITHUB_SMOKE_WRITE: '1' }), false)
  assert.equal(smokeWrites({ ...all, GITHUB_SMOKE_WRITE: '1', GITHUB_SMOKE_ISSUE: 'x' }), false)
  assert.equal(smokeWrites({ ...all, ...issue, GITHUB_SMOKE_WRITE: '1' }), true)
  const text = readFileSync(new URL(import.meta.url), 'utf8')
  for (const revoke of [['/applications', ''].join('/'), ['method', "'DELETE'"].join(': ')]) {
    assert.equal(text.includes(revoke), false, revoke)
  }
})

const headers = (token: string): Record<string, string> => ({
  authorization: `Bearer ${token}`,
  accept: 'application/vnd.github+json',
  'x-github-api-version': '2026-03-10',
  'user-agent': 'baori-smoke',
  'content-type': 'application/json',
})

if (gitHubSmokeOff(process.env) === undefined)
  void test('AC-25: the GitHub smoke searches the listed repository and comments only when asked', async (t) => {
    const env = process.env
    const token = env.GITHUB_SMOKE_TOKEN ?? ''
    const repository = env.GITHUB_SMOKE_REPOSITORY ?? ''
    const q = encodeURIComponent(`repo:${repository} is:issue`)
    const found = await fetch(`${api}/search/issues?q=${q}&per_page=1`, {
      headers: headers(token),
    })
    assert.ok(found.ok, `the search answered ${String(found.status)}`)
    if (!smokeWrites(env)) {
      t.diagnostic('the comment was not checked: set GITHUB_SMOKE_WRITE=1 and GITHUB_SMOKE_ISSUE')
      return
    }
    const address = `${api}/repos/${repository}/issues/${env.GITHUB_SMOKE_ISSUE ?? ''}/comments`
    const body = JSON.stringify({ body: 'A Baori smoke comment.' })
    const made = await fetch(address, { method: 'POST', headers: headers(token), body })
    t.diagnostic(`the comment answered ${String(made.status)}`)
  })
