import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const TOKEN = /^[A-Za-z0-9._-]{20,4096}$/u

export function calendlySmokeOff(env: Env): string | undefined {
  const token = env.CALENDLY_SMOKE_TOKEN ?? ''
  if (token === '') return 'the Calendly smoke is off: set CALENDLY_SMOKE_TOKEN'
  return TOKEN.test(token)
    ? undefined
    : 'the Calendly smoke did not run: CALENDLY_SMOKE_TOKEN must be a personal access token'
}

void test('AC-44: the Calendly smoke skips with no token or a malformed one, and says what to set', (t) => {
  assert.match(calendlySmokeOff({}) ?? '', /is off: set CALENDLY_SMOKE_TOKEN/u)
  assert.match(
    calendlySmokeOff({ CALENDLY_SMOKE_TOKEN: 'abc/../x and more text here' }) ?? '',
    /did not run: .*personal access token/u,
  )
  assert.equal(calendlySmokeOff({ CALENDLY_SMOKE_TOKEN: 'eyJ'.padEnd(40, 'a') }), undefined)
  const reason = calendlySmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (calendlySmokeOff(process.env) === undefined)
  void test('AC-44: with a token, the current user is read, changing nothing', async () => {
    const token = process.env.CALENDLY_SMOKE_TOKEN ?? ''
    const answer = await fetch('https://api.calendly.com/users/me', {
      headers: { authorization: `Bearer ${token}` },
      redirect: 'error',
    })
    const text = await answer.text()
    assert.equal(answer.status, 200, `Calendly answered ${String(answer.status)}`)
    assert.equal(text.includes(token), false, 'the answer echoed the token')
    const { resource } = JSON.parse(text) as { resource?: { uri?: unknown } }
    assert.equal(typeof resource?.uri, 'string')
  })
