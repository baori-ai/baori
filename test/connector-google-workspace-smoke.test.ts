import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const gmail = 'https://gmail.googleapis.com/gmail/v1/users/me'
const needs = [
  'GOOGLE_WORKSPACE_SMOKE_CLIENT_ID',
  'GOOGLE_WORKSPACE_SMOKE_CLIENT_SECRET',
  'GOOGLE_WORKSPACE_SMOKE_REFRESH_TOKEN',
]

/** Why the Google Workspace smoke does not run, or nothing when it runs. It never names a value. */
export function workspaceSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') {
    return 'the Google Workspace smoke is off: set BAORI_LIVE_SMOKE=1'
  }
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  return missing.length > 0
    ? `the Google Workspace smoke did not run: set ${missing.join(', ')}`
    : undefined
}

/** Whether the smoke may send one message: only with GOOGLE_WORKSPACE_SMOKE_WRITE=1 and an address. */
export const smokeSends = (env: Env): boolean =>
  env.GOOGLE_WORKSPACE_SMOKE_WRITE === '1' && (env.GOOGLE_WORKSPACE_SMOKE_TO ?? '') !== ''

void test('AC-13: the Google Workspace smoke skips with no GOOGLE_WORKSPACE_SMOKE_ env, and says what to set', (t) => {
  assert.match(workspaceSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  const on = { BAORI_LIVE_SMOKE: '1' }
  assert.match(workspaceSmokeOff(on) ?? '', /did not run: set GOOGLE_WORKSPACE_SMOKE_CLIENT_ID, /u)
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(workspaceSmokeOff({ ...on, ...all }), undefined)
  const reason = workspaceSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

void test('AC-13: the Google Workspace smoke sends only with GOOGLE_WORKSPACE_SMOKE_WRITE=1 and never revokes', () => {
  const all = { ...Object.fromEntries(needs.map((name) => [name, 'x'])), BAORI_LIVE_SMOKE: '1' }
  const to = { GOOGLE_WORKSPACE_SMOKE_TO: 'x' }
  assert.equal(smokeSends({ ...all, ...to }), false)
  assert.equal(smokeSends({ ...all, ...to, GOOGLE_WORKSPACE_SMOKE_WRITE: 'yes' }), false)
  assert.equal(smokeSends({ ...all, GOOGLE_WORKSPACE_SMOKE_WRITE: '1' }), false)
  assert.equal(smokeSends({ ...all, ...to, GOOGLE_WORKSPACE_SMOKE_WRITE: '1' }), true)
  const text = readFileSync(new URL(import.meta.url), 'utf8')
  assert.doesNotMatch(text, new RegExp(['oauth2.googleapis.com', 'revoke'].join('/'), 'u'))
})

const bearer = (token: string, init: RequestInit = {}): RequestInit => ({
  ...init,
  headers: { authorization: `Bearer ${token}`, 'content-type': 'application/json' },
})

/** Renews the sign-in once and gives the access token. */
async function renew(env: Env): Promise<string> {
  const answer = await fetch('https://oauth2.googleapis.com/token', {
    method: 'POST',
    headers: { 'content-type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({
      grant_type: 'refresh_token',
      client_id: env.GOOGLE_WORKSPACE_SMOKE_CLIENT_ID ?? '',
      client_secret: env.GOOGLE_WORKSPACE_SMOKE_CLIENT_SECRET ?? '',
      refresh_token: env.GOOGLE_WORKSPACE_SMOKE_REFRESH_TOKEN ?? '',
    }).toString(),
  })
  assert.ok(answer.ok, `the renewal answered ${String(answer.status)}`)
  return ((await answer.json()) as { access_token: string }).access_token
}

/** Sends one plain text message to the smoke address, from the account's own address. */
async function sendOnce(token: string, to: string): Promise<number> {
  const profile = await fetch(`${gmail}/profile`, bearer(token))
  const { emailAddress } = (await profile.json()) as { emailAddress: string }
  const text = `From: ${emailAddress}\r\nTo: ${to}\r\nSubject: Baori smoke\r\n\r\nA Baori smoke message.`
  const raw = Buffer.from(text).toString('base64url')
  const sent = await fetch(
    `${gmail}/messages/send`,
    bearer(token, { method: 'POST', body: JSON.stringify({ raw }) }),
  )
  return sent.status
}

if (workspaceSmokeOff(process.env) === undefined)
  void test('AC-13: the Google Workspace smoke renews, searches the inbox and lists events, and sends only when asked', async (t) => {
    const env = process.env
    const token = await renew(env)
    const found = await fetch(
      `${gmail}/messages?q=${encodeURIComponent('in:inbox')}`,
      bearer(token),
    )
    assert.ok(found.ok, `the search answered ${String(found.status)}`)
    const events = 'https://www.googleapis.com/calendar/v3/calendars/primary/events?maxResults=1'
    const listed = await fetch(events, bearer(token))
    assert.ok(listed.ok, `the event list answered ${String(listed.status)}`)
    const sent = smokeSends(env)
      ? `answered ${String(await sendOnce(token, env.GOOGLE_WORKSPACE_SMOKE_TO ?? ''))}`
      : 'not checked: set GOOGLE_WORKSPACE_SMOKE_WRITE=1 and GOOGLE_WORKSPACE_SMOKE_TO to send one'
    t.diagnostic(`the send ${sent}`)
  })
