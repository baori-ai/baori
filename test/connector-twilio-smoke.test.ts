import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const NEEDED = [
  'TWILIO_SMOKE_ACCOUNT_SID',
  'TWILIO_SMOKE_KEY_SID',
  'TWILIO_SMOKE_KEY_SECRET',
] as const

export function twilioSmokeOff(env: Env): string | undefined {
  const missing = NEEDED.filter((name) => (env[name] ?? '') === '')
  if (missing.length > 0) return `the Twilio smoke is off: set ${missing.join(', ')}`
  return /^AC[0-9a-fA-F]{32}$/u.test(env.TWILIO_SMOKE_ACCOUNT_SID ?? '')
    ? undefined
    : 'the Twilio smoke did not run: TWILIO_SMOKE_ACCOUNT_SID must be an Account SID'
}

void test('AC-44: the Twilio smoke skips with no key or a bad account, and says what to set', (t) => {
  assert.match(twilioSmokeOff({}) ?? '', /is off: set TWILIO_SMOKE_ACCOUNT_SID/u)
  const keys = { TWILIO_SMOKE_KEY_SID: 'SKx', TWILIO_SMOKE_KEY_SECRET: 'x' }
  assert.match(
    twilioSmokeOff({ ...keys, TWILIO_SMOKE_ACCOUNT_SID: 'AC1' }) ?? '',
    /did not run: .* Account SID/u,
  )
  const account = `AC${'0'.repeat(32)}`
  assert.equal(twilioSmokeOff({ ...keys, TWILIO_SMOKE_ACCOUNT_SID: account }), undefined)
  const reason = twilioSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (twilioSmokeOff(process.env) === undefined)
  void test('AC-44: with a key, one page of one message reads in the documented list shape', async () => {
    const account = process.env.TWILIO_SMOKE_ACCOUNT_SID ?? ''
    const pair = `${process.env.TWILIO_SMOKE_KEY_SID ?? ''}:${process.env.TWILIO_SMOKE_KEY_SECRET ?? ''}`
    const basic = Buffer.from(pair).toString('base64')
    const answer = await fetch(
      `https://api.twilio.com/2010-04-01/Accounts/${account}/Messages.json?PageSize=1`,
      { headers: { authorization: `Basic ${basic}` } },
    )
    const text = await answer.text()
    assert.equal(answer.status, 200, `Twilio answered ${String(answer.status)}`)
    assert.ok(!text.includes(basic), 'the answer echoed the key')
    const read = JSON.parse(text) as { messages?: unknown; page_size?: unknown }
    assert.ok(Array.isArray(read.messages))
    assert.equal(read.page_size, 1)
  })
