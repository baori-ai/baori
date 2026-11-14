import assert from 'node:assert/strict'
import { test } from 'node:test'

import { FakesBadge, reachWords } from '../src/components/FakesBadge.js'
import { createApi } from '../src/data/api.js'
import { reduceView } from '../src/state/reduce-view.js'
import { emptyView } from '../src/state/view-state.js'
import { render } from './draw-support.js'

const reach = [
  { tool: 'stripe/create-refund', hosts: ['api.stripe.com'] },
  { tool: 'slack/post-message', hosts: ['slack.com'] },
]

void test('AC-37: with no live tools the badge says the tools run on fakes', () => {
  const badge = render(FakesBadge, { live: true })
  assert.ok(badge.includes('live models, real tokens, tools on fakes'))
  assert.ok(badge.includes('data-badge="live-models"'))
  assert.equal(reachWords([]), 'tools on fakes')
})

void test('AC-38: with live tools the badge names each tool and the hosts it reaches', () => {
  const badge = render(FakesBadge, { live: true, reach })
  assert.ok(badge.includes('data-badge="live-tools"'))
  assert.equal(
    reachWords(reach),
    'live tools: stripe/create-refund on api.stripe.com; slack/post-message on slack.com',
  )
})

void test('AC-38: the guard listing reach reaches the view state, and a listing without it adds none', async () => {
  const listing = { agents: [], mode: 'live', allowRemote: false, models: 'live', reach }
  const api = createApi(() => Promise.resolve(new Response(JSON.stringify(listing))))
  const answer = await api.agents()
  const held = reduceView(emptyView, { type: 'agents', ...answer })
  assert.deepEqual(held.reach, reach)
  const bare = reduceView(emptyView, {
    type: 'agents',
    agents: [],
    mode: 'live',
    allowRemote: false,
  })
  assert.equal('reach' in bare, false)
})
