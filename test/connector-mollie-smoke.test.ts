import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const host = 'https://api.mollie.com/v2'

export function mollieSmokeOff(env: Env): string | undefined {
  const key = env.MOLLIE_SMOKE_KEY ?? ''
  if (key === '') return 'the Mollie smoke is off: set MOLLIE_SMOKE_KEY to a test_ API key'
  return key.startsWith('test_')
    ? undefined
    : 'the Mollie smoke did not run: MOLLIE_SMOKE_KEY must be a test_ API key'
}

void test('AC-44: the Mollie smoke skips with no MOLLIE_SMOKE_KEY or a live key, and says what to set', (t) => {
  assert.match(mollieSmokeOff({}) ?? '', /is off: set MOLLIE_SMOKE_KEY/u)
  assert.match(
    mollieSmokeOff({ MOLLIE_SMOKE_KEY: 'live_x' }) ?? '',
    /did not run: .* test_ API key/u,
  )
  assert.equal(mollieSmokeOff({ MOLLIE_SMOKE_KEY: 'test_x' }), undefined)
  const reason = mollieSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (mollieSmokeOff(process.env) === undefined)
  void test('AC-44: with a test key, one page of one payment reads in the documented list shape', async () => {
    const key = process.env.MOLLIE_SMOKE_KEY ?? ''
    const answer = await fetch(`${host}/payments?limit=1`, {
      headers: { authorization: `Bearer ${key}`, accept: 'application/hal+json' },
    })
    const text = await answer.text()
    assert.equal(answer.status, 200, `Mollie answered ${String(answer.status)}`)
    assert.ok(!text.includes(key), 'the answer echoed the key')
    const read = JSON.parse(text) as { count?: unknown; _embedded?: { payments?: unknown } }
    assert.equal(typeof read.count, 'number')
    assert.ok(Array.isArray(read._embedded?.payments))
  })
