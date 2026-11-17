import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const host = 'https://services.leadconnectorhq.com'
const needs = ['GOHIGHLEVEL_SMOKE_TOKEN', 'GOHIGHLEVEL_SMOKE_LOCATION']

export function goHighLevelSmokeOff(env: Env): string | undefined {
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (missing.length === needs.length)
    return `the GoHighLevel smoke is off: set ${needs.join(', ')}`
  return missing.length > 0
    ? `the GoHighLevel smoke did not run: set ${missing.join(', ')}`
    : undefined
}

void test('AC-44: the GoHighLevel smoke skips with no GOHIGHLEVEL_SMOKE_ env, and says what to set', (t) => {
  assert.match(goHighLevelSmokeOff({}) ?? '', /is off: set GOHIGHLEVEL_SMOKE_TOKEN, /u)
  assert.match(
    goHighLevelSmokeOff({ GOHIGHLEVEL_SMOKE_TOKEN: 'x' }) ?? '',
    /did not run: set GOHIGHLEVEL_SMOKE_LOCATION/u,
  )
  assert.equal(
    goHighLevelSmokeOff({ GOHIGHLEVEL_SMOKE_TOKEN: 'x', GOHIGHLEVEL_SMOKE_LOCATION: 'l' }),
    undefined,
  )
  const reason = goHighLevelSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (goHighLevelSmokeOff(process.env) === undefined)
  void test('AC-44: with a token, one contact search page reads and the rate limit headers are sent', async () => {
    const token = process.env.GOHIGHLEVEL_SMOKE_TOKEN ?? ''
    const answer = await fetch(`${host}/contacts/search`, {
      method: 'POST',
      headers: {
        authorization: `Bearer ${token}`,
        version: '2021-07-28',
        'content-type': 'application/json',
        accept: 'application/json',
      },
      body: JSON.stringify({
        locationId: process.env.GOHIGHLEVEL_SMOKE_LOCATION ?? '',
        page: 1,
        pageLimit: 1,
      }),
    })
    const text = await answer.text()
    assert.equal(answer.status, 200, `HighLevel answered ${String(answer.status)}`)
    assert.ok(!text.includes(token), 'the answer echoed the token')
    const read = JSON.parse(text) as { contacts?: unknown[]; total?: number }
    assert.ok(Array.isArray(read.contacts))
    assert.equal(typeof read.total, 'number')
    assert.ok(answer.headers.has('x-ratelimit-interval-milliseconds'))
  })
