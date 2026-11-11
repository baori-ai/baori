import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { ConnectorTools } from '@baori/contract'

import { compileAgent, tool } from '../src/index.js'
import { readAnswers, withAnswer, writeAnswers } from '../src/connectors/recorded.js'
import { resetFakes, Tool } from '../src/testing/index.js'
import { startWorker, type RunningWorker } from '../src/worker/index.js'
import { recording, searching, type Recording } from './connectors/record-support.js'
import { createStep, searchStep, writeTicket } from './connectors/ticket.js'
import { post, stated, type Raw } from './worker-support.js'

interface Bench {
  readonly project: Recording
  readonly hashOf: (name: string) => string
  readonly search: (query: string) => Promise<Raw>
  readonly create: (title: string) => Promise<Raw>
}

const unrecorded = (tool: string): string =>
  `tracker/${tool} has no recorded answer for this call, so on fakes it cannot answer: the call ` +
  'was never recorded, was recorded with another input, or the tool changed since. Run ' +
  `baori connections:record tracker ${tool} --input '<the input as JSON>' with the key of ` +
  'connection tracker set, then play again from the start.'

async function within(body: (bench: Bench) => Promise<void>): Promise<void> {
  const project = await recording()
  let worker: RunningWorker | undefined
  try {
    const tools = ['tracker/search-issues: read', 'tracker/create-issue: write']
    const connections = ['tracker:read', 'tracker:write']
    writeTicket(project.root, { tools, connections, steps: searchStep + createStep })
    const built = await project.build()
    assert.equal(built.code, 0, built.err)
    const plan = await compileAgent({ root: project.root, agent: 'ticket' })
    worker = await startWorker({ root: project.root, plan, port: 0 })
    const running = worker
    const execute = (path: string, input: object): Promise<Raw> =>
      post(running, '/execute', { agent: 'ticket', path, input, context: {}, attempt: 1 })
    const file = join(project.root, '.baori/tools.json')
    const table = JSON.parse(readFileSync(file, 'utf8')) as ConnectorTools
    await body({
      project,
      hashOf: (name) => table.tools[name]?.hash ?? '',
      search: (query) => execute('searchIssues', { query }),
      create: (title) => execute('createIssue', { title }),
    })
  } finally {
    await worker?.stop()
    resetFakes()
    project.drop()
  }
}

void test('AC-24: an MCP call with no recorded answer stops with the sentence that names the record command', () =>
  within(async ({ search, create }) => {
    assert.deepEqual(stated(await search('late parcel')), {
      message: unrecorded('search-issues'),
      retryable: false,
    })
    const write = await create('Printer on fire')
    assert.equal(write.status, 200)
    assert.deepEqual(stated(write), { message: unrecorded('create-issue'), retryable: false })
  }))

void test('AC-24: a call with other arguments than the recorded one, or after the hash changed, is unrecorded', () =>
  within(async ({ project, hashOf, search }) => {
    const hash = hashOf('tracker/search-issues')
    const kept = { tool: 'search-issues', input: { query: 'late parcel' }, answer: { issues: [] } }
    writeAnswers(project.root, withAnswer('tracker', undefined, { ...kept, hash }))
    assert.deepEqual((await search('late parcel')).json, {
      output: { issues: [] },
      source: 'recorded',
    })
    assert.equal(stated(await search('broken box')).message, unrecorded('search-issues'))
    const stale = `sha256:${'0'.repeat(64)}`
    writeAnswers(project.root, withAnswer('tracker', undefined, { ...kept, hash: stale }))
    assert.equal(stated(await search('late parcel')).message, unrecorded('search-issues'))
  }))

void test('a call recorded while the worker runs answers on the next play, with no rebuild', () =>
  within(async ({ project, search, create }) => {
    assert.equal(stated(await search('late parcel')).message, unrecorded('search-issues'))
    const recorded = await project.record('none', ...searching)
    assert.equal(recorded.code, 0, recorded.err)
    assert.deepEqual((await search('late parcel')).json, {
      output: { issues: ['ISSUE-7'] },
      source: 'recorded',
    })
    const hash = readAnswers(project.root, 'tracker')?.calls[0]?.hash ?? ''
    const made = { tool: 'create-issue', hash, input: { title: 'x' }, answer: { text: 'ok' } }
    writeAnswers(project.root, withAnswer('tracker', readAnswers(project.root, 'tracker'), made))
    assert.equal(stated(await create('x')).message, unrecorded('create-issue'))
  }))

void test('a recorded answer that is not what the tool gives back is a stated failure', () =>
  within(async ({ project, hashOf, search }) => {
    const odd = { tool: 'search-issues', input: { query: 'x' }, answer: { issues: 7 } }
    const hash = hashOf('tracker/search-issues')
    writeAnswers(project.root, withAnswer('tracker', undefined, { ...odd, hash }))
    assert.match(stated(await search('x')).message, /returned an output its schema refuses/u)
    writeFileSync(join(project.root, '.baori/pinned/tracker.answers.json'), '{')
    assert.match(
      stated(await search('x')).message,
      /the recorded answers of connection tracker, cannot be read/u,
    )
  }))

void test("AC-52, AC-34: a test's own fake of a connector tool answers before its recorded answer, and each answer says where it came from", async () => {
  Tool.fake(tool('tracker/search-issues'), { issues: ['FAKE-1'] })
  await within(async ({ project, hashOf, search }) => {
    const hash = hashOf('tracker/search-issues')
    const kept = { tool: 'search-issues', input: { query: 'late parcel' }, answer: { issues: [] } }
    writeAnswers(project.root, withAnswer('tracker', undefined, { ...kept, hash }))
    assert.deepEqual((await search('late parcel')).json, {
      output: { issues: ['FAKE-1'] },
      source: 'fake',
    })
  })
  await within(async ({ project, hashOf, search }) => {
    const hash = hashOf('tracker/search-issues')
    const kept = { tool: 'search-issues', input: { query: 'late parcel' }, answer: { issues: [] } }
    writeAnswers(project.root, withAnswer('tracker', undefined, { ...kept, hash }))
    assert.deepEqual((await search('late parcel')).json, {
      output: { issues: [] },
      source: 'recorded',
    })
  })
})
