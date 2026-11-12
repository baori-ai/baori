import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { compileAgent } from '../src/index.js'
import { Memory as MemoryClass } from '../src/memory/Memory.js'
import { Knowledge as KnowledgeClass } from '../src/knowledge/Knowledge.js'
import { Knowledge, Memory, resetFakes } from '../src/testing/index.js'
import { fakeOf, fakeSnapshot } from '../src/testing/registry.js'
import { startWorker } from '../src/worker/index.js'
import { allGrants, memoryDeskProject, usualFlow } from './cases/memory-support.js'

class CustomerNotes extends MemoryClass {}
class Policies extends KnowledgeClass {}

afterEach(() => {
  resetFakes()
})

async function seedsFromWorker(): Promise<unknown> {
  const project = memoryDeskProject({ flow: usualFlow, ...allGrants })
  const plan = await compileAgent({ root: project.root, agent: 'desk' })
  const worker = await startWorker({ root: project.root, plan, port: 0 })
  try {
    const response = await fetch(`${worker.url}/fake`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ agent: 'desk', path: 'notes', step: 'customer-notes' }),
    })
    return await response.json()
  } finally {
    await worker.stop()
    project.drop()
  }
}

void test('memory fake: Memory.fake seeds records by subject id that cross to the worker as data', () => {
  Memory.fake(CustomerNotes, { 'c-42': { lastTopic: 'refund', contacts: 3 } })
  assert.deepEqual(fakeSnapshot(), [
    {
      kind: 'memory',
      name: 'CustomerNotes',
      value: { records: { 'c-42': { lastTopic: 'refund', contacts: 3 } } },
    },
  ])
})

void test('memory fake: the worker answers the guard with the seeded records at no cost', async () => {
  Memory.fake(CustomerNotes, { 'c-42': { lastTopic: 'refund' } })
  assert.deepEqual(await seedsFromWorker(), {
    output: { records: { 'c-42': { lastTopic: 'refund' } } },
    cost: { tokensIn: 0, tokensOut: 0 },
  })
})

void test('memory fake: an unseeded memory answers no records, so a recall gives the defaults', async () => {
  assert.deepEqual(await seedsFromWorker(), {
    output: { records: {} },
    cost: { tokensIn: 0, tokensOut: 0 },
  })
})

void test('knowledge fake: Knowledge.fake keeps sample documents of connection sources by id', () => {
  Knowledge.fake(Policies, { 'returns.md': '# Returns\n\nReturn a parcel within 30 days.' })
  assert.deepEqual(fakeOf('knowledge', 'Policies')?.answer, {
    documents: { 'returns.md': '# Returns\n\nReturn a parcel within 30 days.' },
  })
})
