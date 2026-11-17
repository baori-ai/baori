import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const NEEDED = ['WHATSAPP_SMOKE_PHONE_NUMBER_ID', 'WHATSAPP_SMOKE_TOKEN'] as const

export function whatsappSmokeOff(env: Env): string | undefined {
  const missing = NEEDED.filter((name) => (env[name] ?? '') === '')
  if (missing.length > 0) return `the WhatsApp smoke is off: set ${missing.join(', ')}`
  return /^[0-9]{1,32}$/u.test(env.WHATSAPP_SMOKE_PHONE_NUMBER_ID ?? '')
    ? undefined
    : 'the WhatsApp smoke did not run: WHATSAPP_SMOKE_PHONE_NUMBER_ID must be a phone number id'
}

void test('AC-44: the WhatsApp smoke skips with no token or a bad number id, and says what to set', (t) => {
  assert.match(whatsappSmokeOff({}) ?? '', /is off: set WHATSAPP_SMOKE_PHONE_NUMBER_ID/u)
  const token = { WHATSAPP_SMOKE_TOKEN: 'EAAx' }
  assert.match(
    whatsappSmokeOff({ ...token, WHATSAPP_SMOKE_PHONE_NUMBER_ID: '../me' }) ?? '',
    /did not run: .* phone number id/u,
  )
  assert.equal(whatsappSmokeOff({ ...token, WHATSAPP_SMOKE_PHONE_NUMBER_ID: '1065' }), undefined)
  const reason = whatsappSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (whatsappSmokeOff(process.env) === undefined)
  void test('AC-44: with a token, a read receipt for no message is refused as not valid, sending nothing', async () => {
    const number = process.env.WHATSAPP_SMOKE_PHONE_NUMBER_ID ?? ''
    const token = process.env.WHATSAPP_SMOKE_TOKEN ?? ''
    const answer = await fetch(`https://graph.facebook.com/v26.0/${number}/messages`, {
      method: 'POST',
      headers: { authorization: `Bearer ${token}`, 'content-type': 'application/json' },
      body: JSON.stringify({
        messaging_product: 'whatsapp',
        status: 'read',
        message_id: 'wamid.baorismokenomessage',
      }),
    })
    const text = await answer.text()
    assert.ok(!text.includes(token), 'the answer echoed the token')
    const read = JSON.parse(text) as { error?: { code?: unknown } }
    assert.equal(read.error?.code, 131009, `Meta answered ${String(answer.status)}`)
  })
