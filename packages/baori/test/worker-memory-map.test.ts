import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { compileAgent } from '../src/index.js'
import { startWorker, type RunningWorker } from '../src/worker/index.js'
import { allGrants, memoryDeskProject, usualFlow } from './cases/memory-support.js'
import type { Written } from './config-support.js'

let project: Written
let worker: RunningWorker

before(async () => {
  project = memoryDeskProject({ flow: usualFlow, ...allGrants })
  const plan = await compileAgent({ root: project.root, agent: 'desk' })
  worker = await startWorker({ root: project.root, plan, port: 0 })
})

after(async () => {
  await worker.stop()
  project.drop()
})

const context = { input: { customerId: 'c-42', question: 'Can I return worn shoes?' } }

async function map(path: string, part?: string): Promise<Record<string, unknown>> {
  const response = await fetch(`${worker.url}/map`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ agent: 'desk', path, context, ...(part === undefined ? {} : { part }) }),
  })
  return (await response.json()) as Record<string, unknown>
}

void test('FR-14: the worker maps the about part of a recall line and nothing else', async () => {
  assert.deepEqual(await map('notes', 'about'), { input: 'c-42', reads: ['input.customerId'] })
  assert.deepEqual(await map('notes', 'with'), {})
})

void test('FR-14: the worker maps the for part of a search line', async () => {
  assert.deepEqual(await map('policies', 'for'), {
    input: 'Can I return worn shoes?',
    reads: ['input.question'],
  })
})

void test('FR-14: the worker maps the with part of a remember line', async () => {
  assert.deepEqual(await map('rememberNotes', 'with'), { input: { lastTopic: 'refund' } })
})

void test('FR-14: a memory line asked with no part is refused with a sentence', async () => {
  const answer = await map('notes')
  const error = answer.error as { message: string; retryable: boolean }
  assert.match(error.message, /names no part of the line; ask for about, with or for/)
  assert.equal(error.retryable, false)
})

void test('FR-14: a remember line with no about of its own maps the about of the recall before it', async () => {
  assert.deepEqual(await map('rememberNotes', 'about'), {
    input: 'c-42',
    reads: ['input.customerId'],
  })
})
