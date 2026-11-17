import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const graph = 'https://graph.microsoft.com/v1.0/me'
const login = 'https://login.microsoftonline.com/common/oauth2/v2.0/token'
const needs = [
  'MICROSOFT_365_SMOKE_CLIENT_ID',
  'MICROSOFT_365_SMOKE_CLIENT_SECRET',
  'MICROSOFT_365_SMOKE_REFRESH_TOKEN',
]

/** Why the Microsoft 365 smoke does not run, or nothing when it runs. It never names a value. */
export function microsoftSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') {
    return 'the Microsoft 365 smoke is off: set BAORI_LIVE_SMOKE=1'
  }
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0
    ? `the Microsoft 365 smoke did not run: set ${missing.join(', ')}`
    : undefined
}

/** Whether the smoke may send one message: only with MICROSOFT_365_SMOKE_WRITE=1 and an address. */
export const microsoftSmokeSends = (env: Env): boolean =>
  env.MICROSOFT_365_SMOKE_WRITE === '1' && (env.MICROSOFT_365_SMOKE_TO ?? '') !== ''

void test('AC-44: the Microsoft 365 smoke skips with no MICROSOFT_365_SMOKE_ env, and says what to set', (t) => {
  assert.match(microsoftSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  const on = { BAORI_LIVE_SMOKE: '1' }
  assert.match(microsoftSmokeOff(on) ?? '', /did not run: set MICROSOFT_365_SMOKE_CLIENT_ID, /u)
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(microsoftSmokeOff({ ...on, ...all }), undefined)
  const reason = microsoftSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

void test('AC-44: the Microsoft 365 smoke sends only with MICROSOFT_365_SMOKE_WRITE=1 and an address', () => {
  const all = { ...Object.fromEntries(needs.map((name) => [name, 'x'])), BAORI_LIVE_SMOKE: '1' }
  const to = { MICROSOFT_365_SMOKE_TO: 'x' }
  assert.equal(microsoftSmokeSends({ ...all, ...to }), false)
  assert.equal(microsoftSmokeSends({ ...all, ...to, MICROSOFT_365_SMOKE_WRITE: 'yes' }), false)
  assert.equal(microsoftSmokeSends({ ...all, MICROSOFT_365_SMOKE_WRITE: '1' }), false)
  assert.equal(microsoftSmokeSends({ ...all, ...to, MICROSOFT_365_SMOKE_WRITE: '1' }), true)
})

const bearer = (token: string, init: RequestInit = {}): RequestInit => ({
  ...init,
  headers: { authorization: `Bearer ${token}`, 'content-type': 'application/json' },
})

/** Renews the sign-in once and gives the access token. */
async function renew(env: Env): Promise<string> {
  const answer = await fetch(login, {
    method: 'POST',
    headers: { 'content-type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({
      grant_type: 'refresh_token',
      client_id: env.MICROSOFT_365_SMOKE_CLIENT_ID ?? '',
      client_secret: env.MICROSOFT_365_SMOKE_CLIENT_SECRET ?? '',
      refresh_token: env.MICROSOFT_365_SMOKE_REFRESH_TOKEN ?? '',
    }).toString(),
  })
  assert.ok(answer.ok, `the renewal answered ${String(answer.status)}`)
  return ((await answer.json()) as { access_token: string }).access_token
}

/** Sends one plain text message to the smoke address. */
async function sendOnce(token: string, to: string): Promise<number> {
  const message = {
    subject: 'Baori smoke',
    body: { contentType: 'Text', content: 'A Baori smoke message.' },
    toRecipients: [{ emailAddress: { address: to } }],
  }
  const sent = await fetch(
    `${graph}/sendMail`,
    bearer(token, { method: 'POST', body: JSON.stringify({ message }) }),
  )
  return sent.status
}

if (microsoftSmokeOff(process.env) === undefined)
  void test('AC-44: the Microsoft 365 smoke renews, searches the Inbox and lists events, and sends only when asked', async (t) => {
    const env = process.env
    const token = await renew(env)
    const search = new URLSearchParams({ $search: '"subject:Baori"' }).toString()
    const found = await fetch(`${graph}/mailFolders/inbox/messages?${search}`, bearer(token))
    assert.ok(found.ok, `the search answered ${String(found.status)}`)
    const window = new URLSearchParams({
      startDateTime: new Date().toISOString(),
      endDateTime: new Date(Date.now() + 86_400_000).toISOString(),
    }).toString()
    const listed = await fetch(`${graph}/calendarView?${window}`, bearer(token))
    assert.ok(listed.ok, `the event list answered ${String(listed.status)}`)
    const sent = microsoftSmokeSends(env)
      ? `answered ${String(await sendOnce(token, env.MICROSOFT_365_SMOKE_TO ?? ''))}`
      : 'not checked: set MICROSOFT_365_SMOKE_WRITE=1 and MICROSOFT_365_SMOKE_TO to send one'
    t.diagnostic(`the send ${sent}`)
  })
