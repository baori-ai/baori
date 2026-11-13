import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Plan } from '@baori/contract'

import { unusedStoreGrants } from '../src/compile/memory/grants.js'
import {
  allGrants,
  compileMemoryDesk,
  notesClass,
  refusal,
  usualFlow,
} from './cases/memory-support.js'

const recall = '.recall(CustomerNotes).about((c) => c.input.customerId)'

void test('AC-61: a recall without its grant fails the build naming the memory and the grant line to add', async () => {
  const message = await refusal(compileMemoryDesk({ flow: recall }), 'memory-not-granted')
  assert.match(message, /^desk uses \.recall\(CustomerNotes\) on line 1 of the Desk flow/)
  assert.match(
    message,
    /does not grant customer-notes for it\. Add customer-notes:read under memory:$/,
  )
})

void test('AC-61: a write grant reads nothing, so a recall with only customer-notes:write fails', async () => {
  const run = compileMemoryDesk({ flow: recall, memory: ['customer-notes:write'] })
  assert.match(
    await refusal(run, 'memory-not-granted'),
    /a write grant reads nothing\. Add customer-notes:read/,
  )
})

void test('AC-61: a remember with only the read grant fails naming the write grant', async () => {
  const flow = `${recall}.remember(CustomerNotes).increment('contacts')`
  const run = compileMemoryDesk({ flow, memory: ['customer-notes:read'] })
  assert.match(await refusal(run, 'memory-not-granted'), /Add customer-notes:write under memory:$/)
})

void test('AC-61: a search without its grant fails the build naming the set and the grant line to add', async () => {
  const flow = '.search(Policies).for((c) => c.input.question)'
  const message = await refusal(compileMemoryDesk({ flow }), 'knowledge-not-granted')
  assert.match(
    message,
    /uses \.search\(Policies\) on line 1 .* Add policies:read under knowledge:$/,
  )
})

void test('AC-61: a granted but unused memory or set only warns', async () => {
  const { warnings } = await compileMemoryDesk({
    flow: recall,
    memory: [...allGrants.memory],
    knowledge: [...allGrants.knowledge],
  })
  assert.deepEqual(
    warnings.map((warning) => warning.message),
    [
      'app/support/agents/desk/agent.yaml grants customer-notes:write under memory:, and no line of the desk plan uses it. Use it in the flow, or remove it.',
      'app/support/agents/desk/agent.yaml grants policies:read under knowledge:, and no line of the desk plan uses it. Use it in the flow, or remove it.',
    ],
  )
})

void test('AC-61: the usual flow with every grant compiles with no warning', async () => {
  const { warnings } = await compileMemoryDesk({ flow: usualFlow, ...allGrants })
  assert.deepEqual(warnings, [])
})

void test('AC-61: a memory or search line used only inside an .orUse() fallback counts as a use', async () => {
  const { plan } = await compileMemoryDesk({ flow: usualFlow, ...allGrants })
  const [recalled, searched, remembered] = plan.steps
  assert.ok(searched !== undefined && remembered !== undefined)
  const fallback = { ...searched, orUse: recalled }
  const project = {
    manifest: () => ({
      name: 'desk',
      version: '1.0.0',
      job: 'Desk.',
      risk: 'low' as const,
      memory: [...allGrants.memory],
      knowledge: [...allGrants.knowledge],
    }),
    manifestFile: () => 'app/support/agents/desk/agent.yaml',
  }
  const nested: Plan = { ...plan, steps: [{ ...remembered, orUse: fallback }] }
  const bare: Plan = { ...plan, steps: [remembered] }
  assert.deepEqual(unusedStoreGrants(project, 'desk', nested), [])
  const unused = unusedStoreGrants(project, 'desk', bare)
  assert.equal(unused.length, 2)
})

void test('AC-80: two classes giving one grant name at different layers fail the build with a sentence', async () => {
  const files = { 'app/memory/CustomerNotes.ts': notesClass }
  const message = await refusal(
    compileMemoryDesk({ flow: usualFlow, ...allGrants, files }),
    'store-name-clash',
  )
  assert.match(
    message,
    /^Two memory classes are named customer-notes: app\/memory\/CustomerNotes\.ts and app\/support\/memory\/CustomerNotes\.ts\./,
  )
})

void test("FR-16: another agent's own memory cannot be granted", async () => {
  const files = {
    'app/support/agents/other/agent.yaml': 'name: other\nversion: 1.0.0\njob: Other.\nrisk: low\n',
    'app/support/agents/other/memory/Diary.ts': notesClass.replace('CustomerNotes', 'Diary'),
  }
  const run = compileMemoryDesk({
    flow: usualFlow,
    ...allGrants,
    memory: [...allGrants.memory, 'diary:read'],
    files,
  })
  const message = await refusal(run, 'store-other-agent')
  assert.match(
    message,
    /grants desk diary:read, but app\/support\/agents\/other\/memory\/Diary\.ts is the own class of agent other/,
  )
})
