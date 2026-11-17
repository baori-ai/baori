import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const host = 'https://api.perspective.co'
const needs = ['PERSPECTIVE_SMOKE_TOKEN', 'PERSPECTIVE_SMOKE_FUNNEL']

export function perspectiveSmokeOff(env: Env): string | undefined {
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (missing.length === needs.length)
    return `the Perspective smoke is off: set ${needs.join(', ')}`
  return missing.length > 0
    ? `the Perspective smoke did not run: set ${missing.join(', ')}`
    : undefined
}

void test('AC-44: the Perspective smoke skips with no PERSPECTIVE_SMOKE_ env, and says what to set', (t) => {
  assert.match(perspectiveSmokeOff({}) ?? '', /is off: set PERSPECTIVE_SMOKE_TOKEN, /u)
  assert.match(
    perspectiveSmokeOff({ PERSPECTIVE_SMOKE_TOKEN: 'x' }) ?? '',
    /did not run: set PERSPECTIVE_SMOKE_FUNNEL/u,
  )
  assert.equal(
    perspectiveSmokeOff({ PERSPECTIVE_SMOKE_TOKEN: 'x', PERSPECTIVE_SMOKE_FUNNEL: 'f' }),
    undefined,
  )
  const reason = perspectiveSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (perspectiveSmokeOff(process.env) === undefined)
  void test('AC-44: with a key, reading an absent contact answers 404 in the documented error shape', async () => {
    const token = process.env.PERSPECTIVE_SMOKE_TOKEN ?? ''
    const funnel = encodeURIComponent(process.env.PERSPECTIVE_SMOKE_FUNNEL ?? '')
    const answer = await fetch(`${host}/v1/funnels/${funnel}/contacts/cnt_baori_smoke_absent`, {
      headers: { 'x-perspective-api-key': token, accept: 'application/json' },
    })
    const text = await answer.text()
    assert.equal(answer.status, 404, `Perspective answered ${String(answer.status)}`)
    assert.ok(!text.includes(token), 'the answer echoed the key')
    const read = JSON.parse(text) as { error?: unknown; status?: unknown }
    assert.equal(typeof read.error, 'string')
    assert.equal(read.status, 404)
  })
