import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const PAT = /^[A-Za-z0-9._-]{20,4096}$/u

export function airtableSmokeOff(env: Env): string | undefined {
  const token = env.AIRTABLE_SMOKE_TOKEN ?? ''
  if (token === '') return 'the Airtable smoke is off: set AIRTABLE_SMOKE_TOKEN'
  if (!PAT.test(token)) {
    return 'the Airtable smoke did not run: AIRTABLE_SMOKE_TOKEN must be a personal access token'
  }
  return undefined
}

void test('AC-44: the Airtable smoke skips with no token or a malformed one, and says what to set', (t) => {
  assert.match(airtableSmokeOff({}) ?? '', /is off: set AIRTABLE_SMOKE_TOKEN/u)
  const odd = { AIRTABLE_SMOKE_TOKEN: 'key/../x and more' }
  assert.match(airtableSmokeOff(odd) ?? '', /did not run: .*personal access token/u)
  const shaped = `patAAAAAAAAAAAAAA.${'0'.repeat(64)}`
  assert.equal(airtableSmokeOff({ AIRTABLE_SMOKE_TOKEN: shaped }), undefined)
  const why = airtableSmokeOff(process.env)
  if (why !== undefined) t.diagnostic(why)
})

if (airtableSmokeOff(process.env) === undefined)
  void test('AC-44: with a token, the bases it reaches are listed, changing nothing', async () => {
    const token = process.env.AIRTABLE_SMOKE_TOKEN ?? ''
    const reply = await fetch('https://api.airtable.com/v0/meta/bases', {
      headers: { authorization: `Bearer ${token}` },
      redirect: 'error',
    })
    const body = await reply.text()
    assert.equal(reply.status, 200, `Airtable answered ${String(reply.status)}`)
    assert.equal(body.includes(token), false, 'the answer echoed the token')
    assert.ok(Array.isArray((JSON.parse(body) as { bases?: unknown }).bases))
  })
