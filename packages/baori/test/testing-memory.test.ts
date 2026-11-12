import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { compileAgent } from '../src/index.js'
import { Memory as MemoryClass } from '../src/memory/Memory.js'
import { Knowledge as KnowledgeClass } from '../src/knowledge/Knowledge.js'
import { Knowledge, Memory, resetFakes } from '../src/testing/index.js'
import { fakeOf, fakeSnapshot } from '../src/testing/registry.js'
import { recordReport } from '../src/testing/reports.js'
import { startWorker } from '../src/worker/index.js'
import { allGrants, memoryDeskProject, usualFlow } from './cases/memory-support.js'

class CustomerNotes extends MemoryClass {}
class Policies extends KnowledgeClass {}
class ShopNotes extends MemoryClass {}

afterEach(() => {
  resetFakes()
})

async function postToWorker(route: string, body: object): Promise<unknown> {
  const project = memoryDeskProject({ flow: usualFlow, ...allGrants })
  const plan = await compileAgent({ root: project.root, agent: 'desk' })
  const worker = await startWorker({ root: project.root, plan, port: 0 })
  try {
    const response = await fetch(`${worker.url}${route}`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ agent: 'desk', ...body }),
    })
    return await response.json()
  } finally {
    await worker.stop()
    project.drop()
  }
}

const seedsFromWorker = (): Promise<unknown> =>
  postToWorker('/fake', { path: 'notes', step: 'customer-notes' })

function sentenceOf(check: () => void): string {
  try {
    check()
  } catch (error) {
    assert.ok(error instanceof assert.AssertionError, String(error))
    return error.message
  }
  return assert.fail('the assertion passed')
}

const remembered = (subject: string, fields: object): void => {
  recordReport({ memory: 'customer-notes', verb: 'remember', subject, fields })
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

void test('knowledge fake: the worker answers the guard with the sample documents at no cost', async () => {
  Knowledge.fake(Policies, { 'returns.md': '# Returns\n\nWithin 30 days.' })
  assert.deepEqual(await postToWorker('/fake', { path: 'policies', step: 'policies' }), {
    output: { documents: { 'returns.md': '# Returns\n\nWithin 30 days.' } },
    cost: { tokensIn: 0, tokensOut: 0 },
  })
})

void test('AC-19: a would remember the guard reports to the worker is what assertRemembered reads', async () => {
  const body = { path: 'remember-customer-notes', memory: 'customer-notes', verb: 'remember' }
  assert.deepEqual(
    await postToWorker('/report', { ...body, subject: 'c-42', fields: { lastTopic: 'refund' } }),
    {},
  )
  Memory.assertRemembered(CustomerNotes, 'c-42', { lastTopic: 'refund' })
  assert.match(
    sentenceOf(() => {
      Memory.assertNothingRemembered(CustomerNotes)
    }),
    /remembered/,
  )
})

void test('AC-64: Memory.assertRecalled passes on a recall and fails with a sentence without one', () => {
  assert.equal(
    sentenceOf(() => {
      Memory.assertRecalled(CustomerNotes, 'c-42')
    }),
    'CustomerNotes was not recalled about c-42.',
  )
  assert.equal(
    sentenceOf(() => {
      Memory.assertRecalled(CustomerNotes)
    }),
    'CustomerNotes was not recalled.',
  )
  recordReport({ memory: 'customer-notes', verb: 'recall', subject: 'c-42', fields: {} })
  Memory.assertRecalled(CustomerNotes, 'c-42')
  Memory.assertRecalled(CustomerNotes)
  assert.equal(
    sentenceOf(() => {
      Memory.assertRecalled(CustomerNotes, 'c-7')
    }),
    'CustomerNotes was not recalled about c-7.',
  )
})

void test('AC-64: Memory.assertRemembered names what was remembered when the fields differ', () => {
  assert.equal(
    sentenceOf(() => {
      Memory.assertRemembered(CustomerNotes, 'c-42')
    }),
    'CustomerNotes remembered nothing about c-42.',
  )
  remembered('c-42', { lastTopic: 'delivery', contacts: 4 })
  Memory.assertRemembered(CustomerNotes, 'c-42')
  Memory.assertRemembered(CustomerNotes, 'c-42', { contacts: 4 })
  assert.equal(
    sentenceOf(() => {
      Memory.assertRemembered(CustomerNotes, 'c-42', { lastTopic: 'refund' })
    }),
    'CustomerNotes did not remember {"lastTopic":"refund"} about c-42; it remembered {"lastTopic":"delivery","contacts":4}.',
  )
})

void test('AC-64: Memory.assertForgotten and assertNothingRemembered fail with a sentence', () => {
  assert.equal(
    sentenceOf(() => {
      Memory.assertForgotten(CustomerNotes, 'c-42')
    }),
    'CustomerNotes was not forgotten about c-42.',
  )
  recordReport({ memory: 'customer-notes', verb: 'forget', subject: 'c-42' })
  Memory.assertForgotten(CustomerNotes, 'c-42')
  Memory.assertNothingRemembered(CustomerNotes)
  remembered('c-42', { lastTopic: 'refund' })
  assert.equal(
    sentenceOf(() => {
      Memory.assertNothingRemembered(CustomerNotes)
    }),
    'CustomerNotes was to remember nothing, and it remembered {"lastTopic":"refund"} about c-42.',
  )
})

void test('AC-64: Knowledge.assertSearched and assertNotSearched read the searches with a sentence', () => {
  Knowledge.assertNotSearched(Policies)
  assert.equal(
    sentenceOf(() => {
      Knowledge.assertSearched(Policies)
    }),
    'Policies was not searched.',
  )
  recordReport({ set: 'policies', verb: 'search', question: 'Where is my Refund?' })
  Knowledge.assertSearched(Policies)
  Knowledge.assertSearched(Policies, 'refund')
  assert.equal(
    sentenceOf(() => {
      Knowledge.assertSearched(Policies, 'delivery')
    }),
    'Policies was not searched for "delivery"; it was searched for "Where is my Refund?".',
  )
  assert.equal(
    sentenceOf(() => {
      Knowledge.assertNotSearched(Policies)
    }),
    'Policies was not to be searched, and it was searched for "Where is my Refund?".',
  )
})

void test('AC-64: a report naming no verb or no memory is let go, and resetFakes clears the reports', () => {
  recordReport({ memory: 'customer-notes', subject: 'c-42' })
  recordReport({ verb: 'recall', subject: 'c-42' })
  recordReport({ memory: 'shop-notes', verb: 'remember', fields: [] })
  recordReport({ set: 'policies', verb: 'search', question: 3 })
  Memory.assertNothingRemembered(CustomerNotes)
  assert.equal(
    sentenceOf(() => {
      Memory.assertNothingRemembered(ShopNotes)
    }),
    'ShopNotes was to remember nothing, and it remembered {}.',
  )
  assert.equal(
    sentenceOf(() => {
      Knowledge.assertSearched(Policies, 'refund')
    }),
    'Policies was not searched for "refund"; it was searched for no question.',
  )
  resetFakes()
  Knowledge.assertNotSearched(Policies)
})
