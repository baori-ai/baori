import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

type Env = Readonly<Record<string, string | undefined>>

const address = 'https://api.mistral.ai/v1/chat/completions'
const model = 'mistral-small-2603'

/** Why the Mistral smoke does not run, or nothing when it runs. It never names a value. */
export function mistralSmokeOff(env: Env): string | undefined {
  if (env.BAORI_LIVE_SMOKE !== '1') return 'the Mistral smoke is off: set BAORI_LIVE_SMOKE=1'
  return (env.MISTRAL_API_KEY ?? '') === ''
    ? 'the Mistral smoke did not run: set MISTRAL_API_KEY'
    : undefined
}

void test('AC-6: the Mistral smoke skips with no opt-in, says what to set and is opted in nowhere', (t) => {
  assert.match(mistralSmokeOff({}) ?? '', /is off: set BAORI_LIVE_SMOKE=1$/u)
  assert.match(mistralSmokeOff({ BAORI_LIVE_SMOKE: '1' }) ?? '', /set MISTRAL_API_KEY$/u)
  assert.equal(mistralSmokeOff({ BAORI_LIVE_SMOKE: '1', MISTRAL_API_KEY: 'x' }), undefined)
  assert.equal(
    mistralSmokeOff({ MISTRAL_API_KEY: 'x' }),
    'the Mistral smoke is off: set BAORI_LIVE_SMOKE=1',
  )
  const workflows = readdirSync(new URL('../.github/workflows/', import.meta.url)).map(
    (name) => `.github/workflows/${name}`,
  )
  for (const file of ['package.json', 'lefthook.yml', 'scripts/checks/stages.mjs', ...workflows]) {
    const text = readFileSync(new URL(`../${file}`, import.meta.url), 'utf8')
    assert.equal(text.includes('BAORI_LIVE_SMOKE'), false, `${file} opts the smoke in`)
  }
  const reason = mistralSmokeOff(process.env)
  if (reason !== undefined) t.diagnostic(reason)
})

const forced = {
  model,
  max_tokens: 64,
  messages: [{ role: 'user', content: 'Answer with ok set to true.' }],
  tools: [
    {
      type: 'function',
      function: {
        name: 'answer',
        parameters: { type: 'object', properties: { ok: { type: 'boolean' } }, required: ['ok'] },
      },
    },
  ],
  tool_choice: 'any',
}

interface Reply {
  choices?: { message?: { tool_calls?: { function?: { name?: string } }[] } }[]
  usage?: { prompt_tokens?: number }
}

if (mistralSmokeOff(process.env) === undefined)
  void test('AC-3, AC-6: one forced tool call to Mistral answers the answer function', async (t) => {
    const key = process.env.MISTRAL_API_KEY ?? ''
    const answered = await fetch(address, {
      method: 'POST',
      headers: { authorization: `Bearer ${key}`, 'content-type': 'application/json' },
      body: JSON.stringify(forced),
    })
    assert.ok(answered.ok, `Mistral answered ${String(answered.status)}`)
    const reply = (await answered.json()) as Reply
    const name = reply.choices?.[0]?.message?.tool_calls?.[0]?.function?.name
    assert.equal(name, 'answer', 'the answer held no answer function call')
    t.diagnostic(`usage reported: ${String(reply.usage?.prompt_tokens !== undefined)}`)
  })
