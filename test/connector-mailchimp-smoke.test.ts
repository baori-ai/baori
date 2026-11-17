import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const KEY = /^[0-9a-f]{32}-(us[0-9]{1,3})$/u

export function mailchimpSmokeOff(env: Env): string | undefined {
  const key = env.MAILCHIMP_SMOKE_KEY ?? ''
  if (key === '') return 'the Mailchimp smoke is off: set MAILCHIMP_SMOKE_KEY'
  return KEY.test(key)
    ? undefined
    : 'the Mailchimp smoke did not run: MAILCHIMP_SMOKE_KEY must be an API key ending in its data centre, such as -us21'
}

void test('AC-44: the Mailchimp smoke skips with no key or a malformed one, and says what to set', (t) => {
  assert.match(mailchimpSmokeOff({}) ?? '', /is off: set MAILCHIMP_SMOKE_KEY/u)
  assert.match(
    mailchimpSmokeOff({ MAILCHIMP_SMOKE_KEY: 'abc-us21/../x' }) ?? '',
    /did not run: .*data centre/u,
  )
  assert.equal(mailchimpSmokeOff({ MAILCHIMP_SMOKE_KEY: `${'a'.repeat(32)}-us21` }), undefined)
  const reason = mailchimpSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (mailchimpSmokeOff(process.env) === undefined)
  void test('AC-44: with a key, the ping on its data centre answers healthy, changing nothing', async () => {
    const key = process.env.MAILCHIMP_SMOKE_KEY ?? ''
    const dc = KEY.exec(key)?.[1] ?? ''
    const answer = await fetch(`https://${dc}.api.mailchimp.com/3.0/ping`, {
      headers: { authorization: `Bearer ${key}` },
      redirect: 'error',
    })
    const text = await answer.text()
    assert.equal(answer.status, 200, `Mailchimp answered ${String(answer.status)}`)
    assert.equal(text.includes(key), false, 'the answer echoed the key')
    assert.equal(typeof (JSON.parse(text) as { health_status?: unknown }).health_status, 'string')
  })
