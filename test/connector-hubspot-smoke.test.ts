import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const api = 'https://api.hubapi.com'
const families = ['2026-09', '2026-03'] as const
const needs = [
  'HUBSPOT_SMOKE_CLIENT_ID',
  'HUBSPOT_SMOKE_CLIENT_SECRET',
  'HUBSPOT_SMOKE_REFRESH_TOKEN',
  'HUBSPOT_SMOKE_CONTACT',
]

/** Why the HubSpot smoke does not run, or nothing when it runs. It never names a value. */
export function hubspotSmokeOff(env: Env): string | undefined {
  const missing = needs.filter((name) => (env[name] ?? '') === '')
  if (missing.length === needs.length) return `the HubSpot smoke is off: set ${needs.join(', ')}`
  return missing.length > 0 ? `the HubSpot smoke did not run: set ${missing.join(', ')}` : undefined
}

/** Whether the smoke may write a note on the real account: only with HUBSPOT_SMOKE_WRITE=1. */
export const smokeWrites = (env: Env): boolean => env.HUBSPOT_SMOKE_WRITE === '1'

void test('AC-33: the HubSpot smoke reads only unless HUBSPOT_SMOKE_WRITE=1 is set as well', () => {
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(smokeWrites(all), false)
  assert.equal(smokeWrites({ ...all, HUBSPOT_SMOKE_WRITE: 'yes' }), false)
  assert.equal(smokeWrites({ ...all, HUBSPOT_SMOKE_WRITE: '1' }), true)
})

void test('AC-33: the HubSpot smoke skips with no HUBSPOT_SMOKE_ env, and says what to set', (t) => {
  assert.match(hubspotSmokeOff({}) ?? '', /is off: set HUBSPOT_SMOKE_CLIENT_ID, /u)
  const one = { HUBSPOT_SMOKE_CLIENT_ID: 'x' }
  assert.match(hubspotSmokeOff(one) ?? '', /did not run: set HUBSPOT_SMOKE_CLIENT_SECRET, /u)
  const all = Object.fromEntries(needs.map((name) => [name, 'x']))
  assert.equal(hubspotSmokeOff(all), undefined)
  const reason = hubspotSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

interface Tokens {
  readonly access_token: string
  readonly refresh_token?: string
}

const form = (fields: Record<string, string>): RequestInit => ({
  method: 'POST',
  headers: { 'content-type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams(fields).toString(),
})

/** Renews on each token path family in turn, and names the one that answered. */
async function renew(env: Env): Promise<{ family: string; tokens: Tokens }> {
  const fields = {
    grant_type: 'refresh_token',
    client_id: env.HUBSPOT_SMOKE_CLIENT_ID ?? '',
    client_secret: env.HUBSPOT_SMOKE_CLIENT_SECRET ?? '',
    refresh_token: env.HUBSPOT_SMOKE_REFRESH_TOKEN ?? '',
  }
  for (const family of families) {
    const answer = await fetch(`${api}/oauth/${family}/token`, form(fields))
    if (answer.ok) return { family, tokens: (await answer.json()) as Tokens }
  }
  return assert.fail('neither token path family renewed the sign-in')
}

const bearer = (tokens: Tokens, init: RequestInit = {}): RequestInit => ({
  ...init,
  headers: { authorization: `Bearer ${tokens.access_token}`, 'content-type': 'application/json' },
})

/** Writes a note on the test contact and reads it back, or says a further scope was needed. */
async function noteRoundTrip(tokens: Tokens, contact: string): Promise<string> {
  const body = JSON.stringify({
    properties: { hs_note_body: 'Baori smoke note.', hs_timestamp: new Date().toISOString() },
    associations: [
      {
        to: { id: contact },
        types: [{ associationCategory: 'HUBSPOT_DEFINED', associationTypeId: 202 }],
      },
    ],
  })
  const made = await fetch(
    `${api}/crm/objects/2026-09/notes`,
    bearer(tokens, { method: 'POST', body }),
  )
  if (made.status === 403) return 'yes: the note write was refused for scope'
  assert.ok(made.ok, `the note write answered ${String(made.status)}`)
  const { id } = (await made.json()) as { id: string }
  const read = await fetch(`${api}/crm/objects/2026-09/notes/${id}`, bearer(tokens))
  assert.ok(read.ok, `the note read answered ${String(read.status)}`)
  return 'no: the contacts and deals scopes wrote and read the note'
}

if (hubspotSmokeOff(process.env) === undefined)
  void test('AC-39: the HubSpot smoke renews, reads a contact, writes a note only when asked, and reports what HubSpot answered', async (t) => {
    const env = process.env
    const { family, tokens } = await renew(env)
    t.diagnostic(`token path family that answered: ${family}`)
    const rotated =
      tokens.refresh_token !== undefined && tokens.refresh_token !== env.HUBSPOT_SMOKE_REFRESH_TOKEN
    t.diagnostic(`the refresh token rotated: ${rotated ? 'yes' : 'no'}`)
    const contact = env.HUBSPOT_SMOKE_CONTACT ?? ''
    const read = await fetch(`${api}/crm/objects/2026-09/contacts/${contact}`, bearer(tokens))
    assert.ok(read.ok, `the contact read answered ${String(read.status)}`)
    const notes = smokeWrites(env)
      ? await noteRoundTrip(tokens, contact)
      : 'not checked: set HUBSPOT_SMOKE_WRITE=1 to write a note on the test contact'
    t.diagnostic(`notes needed a further scope: ${notes}`)
  })
