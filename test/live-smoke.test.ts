import assert from 'node:assert/strict'
import { test } from 'node:test'

import { devHeaders, eventsUntil, keyed, startDev, stopLeftovers } from './cli-harness.js'
import type { StreamEvent } from './worker-harness.js'

/** Five cents, in the currency config/models.ts prices acme-shop's models in. */
const MOST_COST = 0.05

/** The live smoke spends real tokens, so it runs only when both the key and the opt-in are set. */
const liveSmokeWanted = (env: NodeJS.ProcessEnv): boolean =>
  (env.ANTHROPIC_API_KEY ?? '') !== '' && env.BAORI_LIVE_SMOKE === '1'

interface Cost {
  readonly money?: { readonly amount: number; readonly currency: string }
  readonly tokensIn?: number
  readonly tokensOut?: number
}

const costOf = (event: StreamEvent): Cost => event.value?.cost ?? {}

const named = (seen: readonly StreamEvent[], name: string): StreamEvent[] =>
  seen.filter((event) => event.name === name)

const ended = (event: StreamEvent): boolean =>
  event.type === 'RUN_FINISHED' || event.type === 'RUN_ERROR'

void test('AC-20: the live smoke is off by default and needs ANTHROPIC_API_KEY and BAORI_LIVE_SMOKE=1', (t) => {
  assert.equal(liveSmokeWanted({}), false)
  assert.equal(liveSmokeWanted({ ANTHROPIC_API_KEY: 'sk-ant-x' }), false)
  assert.equal(liveSmokeWanted({ BAORI_LIVE_SMOKE: '1' }), false)
  assert.equal(liveSmokeWanted({ ANTHROPIC_API_KEY: '', BAORI_LIVE_SMOKE: '1' }), false)
  assert.equal(liveSmokeWanted({ ANTHROPIC_API_KEY: 'sk-ant-x', BAORI_LIVE_SMOKE: 'yes' }), false)
  assert.equal(liveSmokeWanted({ ANTHROPIC_API_KEY: 'sk-ant-x', BAORI_LIVE_SMOKE: '1' }), true)
  if (!liveSmokeWanted(process.env)) {
    t.diagnostic(
      'the live smoke did not run: set ANTHROPIC_API_KEY and BAORI_LIVE_SMOKE=1 to spend real tokens',
    )
  }
})

const startRefund = async (view: string): Promise<string> => {
  const agent = (await (await fetch(`${view}/api/agents/refund`, keyed)).json()) as {
    samples: unknown[]
  }
  const started = await fetch(`${view}/api/runs`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...devHeaders },
    body: JSON.stringify({ agent: 'refund', input: agent.samples[0] }),
  })
  return ((await started.json()) as { runId: string }).runId
}

const expectPricedUnderFiveCents = (seen: readonly StreamEvent[]): void => {
  const attempts = named(seen, 'model.attempt')
  assert.ok(
    attempts.some((event) => event.value?.outcome === 'answered'),
    'no answered model.attempt',
  )
  for (const attempt of attempts) {
    const cost = costOf(attempt)
    assert.ok((cost.tokensIn ?? 0) > 0 && cost.money !== undefined, JSON.stringify(attempt.value))
  }
  const spent = attempts.reduce((sum, event) => sum + (costOf(event).money?.amount ?? 0), 0)
  assert.ok(spent > 0 && spent < MOST_COST, `the attempts cost ${String(spent)}`)
  const total = (named(seen, 'cost.updated').at(-1)?.value?.runTotal ?? {}) as Cost
  assert.ok(
    (total.money?.amount ?? MOST_COST) < MOST_COST,
    `cost.updated says ${JSON.stringify(total)}`,
  )
}

if (liveSmokeWanted(process.env)) {
  void test('AC-20: the acme-shop refund agent runs live to its approval for under five cents', async () => {
    const dev = startDev({ args: ['--live'], detached: true })
    try {
      await dev.serving()
      assert.ok(
        dev.lines().some((line) => line.includes('Models are live')),
        dev.lines().join('\n'),
      )
      const view = dev.value(/View: (\S+)\//)
      const runId = await startRefund(view)
      const seen = await eventsUntil(`${view}/api/runs/${runId}/events`, (events) =>
        events.some((event) => event.name === 'approval.requested' || ended(event)),
      )
      expectPricedUnderFiveCents(seen)
      assert.equal(
        named(seen, 'approval.requested').length,
        1,
        'the run is not waiting at its approval',
      )
      assert.ok(!seen.some(ended), 'the run ended instead of waiting at its approval')
    } finally {
      if (dev.child.exitCode === null) process.kill(-(dev.child.pid ?? 0), 'SIGINT')
      await dev.ended
      stopLeftovers()
    }
  })
}
