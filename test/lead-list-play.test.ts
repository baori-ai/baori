import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { devHeaders, eventsUntil, stopLeftovers, type Dev } from './cli-harness.js'
import { leadsCopy, playLeads } from './connectors/lead-follow-up.js'
import { finished } from './worker-harness.js'

let copy: ReturnType<typeof leadsCopy>
let dev: Dev

before(async () => {
  copy = leadsCopy()
  dev = await playLeads(copy.root)
})

after(async () => {
  process.kill(-(dev.child.pid ?? 0), 'SIGINT')
  await dev.ended
  stopLeftovers()
  copy.drop()
})

void test('AC-156: the loop example builds and runs on fakes, one step for each lead of the list', async () => {
  const api = dev.value(/Run API: (\S+)/u)
  const leads = [
    { id: 'a', message: 'Could you send a price list?' },
    { id: 'b', message: 'Nice to meet you at the fair.' },
    { id: 'c', message: 'We need a quote this week.' },
  ]
  const started = await fetch(api, {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...devHeaders },
    body: JSON.stringify({ agent: 'lead-list', input: { leads } }),
  })
  assert.equal(started.status, 202)
  const { runId } = (await started.json()) as { runId: string }
  const seen = await eventsUntil(`${api}/${runId}/events`, finished)
  const last = seen.at(-1) as { outcome?: string; result?: unknown } | undefined
  assert.equal(last?.outcome, 'completed')
  assert.deepEqual(last.result, { first: ['a', 'c'], later: ['b'] })
  const items = seen.filter(
    (event) => event.type === 'STEP_FINISHED' && String(event.stepName).endsWith('.verdict'),
  )
  assert.equal(items.length, leads.length)
})
