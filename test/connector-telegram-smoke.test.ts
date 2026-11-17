import assert from 'node:assert/strict'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const NEEDED = ['TELEGRAM_SMOKE_TOKEN'] as const

export function telegramSmokeOff(env: Env): string | undefined {
  const missing = NEEDED.filter((name) => (env[name] ?? '') === '')
  if (missing.length > 0) return `the Telegram smoke is off: set ${missing.join(', ')}`
  return /^[0-9]+:[A-Za-z0-9_-]+$/u.test(env.TELEGRAM_SMOKE_TOKEN ?? '')
    ? undefined
    : 'the Telegram smoke did not run: TELEGRAM_SMOKE_TOKEN must be a bot token'
}

void test('AC-44: the Telegram smoke skips with no token or a malformed one, and says what to set', (t) => {
  assert.match(telegramSmokeOff({}) ?? '', /is off: set TELEGRAM_SMOKE_TOKEN/u)
  assert.match(
    telegramSmokeOff({ TELEGRAM_SMOKE_TOKEN: '123/../getMe' }) ?? '',
    /did not run: .* bot token/u,
  )
  assert.equal(telegramSmokeOff({ TELEGRAM_SMOKE_TOKEN: '123:ABC-x_9' }), undefined)
  const reason = telegramSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

if (telegramSmokeOff(process.env) === undefined)
  void test('AC-44: with a token, a chat read for no chat is refused as not found, sending nothing', async () => {
    const token = process.env.TELEGRAM_SMOKE_TOKEN ?? ''
    const answer = await fetch(`https://api.telegram.org/bot${token}/getChat?chat_id=1`)
    const text = await answer.text()
    assert.ok(!text.includes(token), 'the answer echoed the token')
    const read = JSON.parse(text) as { ok?: unknown; error_code?: unknown }
    assert.equal(read.ok, false, `Telegram answered ${String(answer.status)}`)
    assert.equal(read.error_code, 400)
  })
