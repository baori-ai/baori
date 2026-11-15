import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

import { compileAgent } from 'baori'

const root = fileURLToPath(new URL('../..', import.meta.url))

void test('AC-30: the follow-up compiles to a lookup, three gates, a draft, and each write behind its own approval', async () => {
  const plan = await compileAgent({ root, agent: 'follow-up' })
  assert.deepEqual(
    plan.steps.map((step) => `${step.kind}:${step.id}`),
    [
      'tool:contact',
      'gate:unlessInputContactId',
      'gate:unlessContact',
      'gate:unlessContactPropertiesEmail',
      'ai:draft',
      'approval:sendFollowUp',
      'tool:sent',
      'approval:saveNote',
      'tool:note',
    ],
  )
  const binds = plan.steps.flatMap((step) => (step.kind === 'approval' ? [step.binds] : []))
  assert.deepEqual(binds, ['sent', 'note'])
  assert.deepEqual(plan.connections, [
    'hubspot:read',
    'hubspot:write',
    'mail:write',
    'anthropic:read',
  ])
})
