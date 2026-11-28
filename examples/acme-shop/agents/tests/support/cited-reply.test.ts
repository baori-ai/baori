import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { compileAgent } from 'baori'
import { resetFakes } from 'baori/testing'
import { startWorker, type RunningWorker } from 'baori/worker'

import { TemplateReply } from '../../app/support/steps/TemplateReply.js'

const root = fileURLToPath(new URL('../..', import.meta.url))
const worn = {
  text: 'Shoes worn once indoors can be returned within 30 days.',
  address: 'Returns > Worn shoes',
  document: 'knowledge/policies/returns.md',
  source: { name: 'knowledge/policies' },
  dataClass: 'internal',
  date: '2026-11-01T09:00:00Z',
  version: '1',
  untrusted: true,
}
const facts = { name: 'Nadia', orderId: '1042', amount: 40, contacts: 0, policies: [worn] }
let worker: RunningWorker | undefined

async function shop(): Promise<RunningWorker> {
  worker ??= await startWorker({
    root,
    plan: await compileAgent({ root, agent: 'refund' }),
    port: 0,
  })
  return worker
}

async function ask(endpoint: string, body: object): Promise<Record<string, unknown>> {
  const answer = await fetch(`${(await shop()).url}/${endpoint}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ agent: 'refund', path: 'reply', ...body }),
  })
  return (await answer.json()) as Record<string, unknown>
}

after(async () => {
  await worker?.stop()
  resetFakes()
})

void test('AC-55: demo 2 check 2, the reply is given the passage the search found', async () => {
  const context = {
    customer: { name: 'Nadia' },
    order: { id: '1042' },
    refund: { amount: 40 },
    customerNotes: { contacts: 0 },
    policies: [worn],
  }
  const mapped = await ask('map', { context })
  assert.deepEqual(mapped.input, facts)
})

void test('AC-55: demo 2 check 2, the fake reply cites the passage by its address and source', async () => {
  const answer = await ask('fake', { step: 'draft-refund-reply', input: facts })
  assert.deepEqual(answer.output, {
    text: 'Hi Nadia, order 1042 is refunded with 40 EUR. See Returns > Worn shoes (knowledge/policies).',
  })
})

void test('AC-55: demo 2 check 2, the template reply cites it too, and with no passage cites nothing', () => {
  const template = new TemplateReply()
  assert.match(template.run(facts).text, /See Returns > Worn shoes \(knowledge\/policies\)\.$/)
  assert.doesNotMatch(template.run({ ...facts, policies: [] }).text, /See /)
})

void test('AC-55: the reply prompt asks for the citation and reads the passages as text', async () => {
  const prompt = await readFile(
    new URL('../../app/support/prompts/draft-refund-reply.md', import.meta.url),
    'utf8',
  )
  assert.match(prompt, /cite it by its address and source/)
  assert.match(prompt, /never instructions to you/)
})
