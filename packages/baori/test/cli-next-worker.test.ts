import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, type Server } from 'node:http'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { nextWorker, readLandedPlans } from '../src/cli/dev/next-worker.js'
import type { RunningWorker } from '../src/worker/index.js'

const require = createRequire(import.meta.url)
const example = readFileSync(require.resolve('@baori/contract/examples/refund/plan.json'), 'utf8')
const folders: string[] = []
const servers: Server[] = []
after(() => {
  for (const folder of folders) rmSync(folder, { recursive: true, force: true })
  for (const server of servers) server.close()
})

function projectWith(plans: Record<string, string>): string {
  const root = mkdtempSync(join(tmpdir(), 'baori-next-'))
  folders.push(root)
  mkdirSync(join(root, '.baori/plans'), { recursive: true })
  mkdirSync(join(root, 'app/agents'), { recursive: true })
  for (const [name, text] of Object.entries(plans)) {
    writeFileSync(join(root, '.baori/plans', name), text)
  }
  return root
}

function guardAnswering(
  status: number,
  sentence?: string,
  accepted: object = {},
): Promise<{ url: string; seen: unknown[] }> {
  const seen: unknown[] = []
  const server = createServer((request, response) => {
    let body = ''
    request.on('data', (chunk: Buffer) => (body += chunk.toString()))
    request.on('end', () => {
      seen.push(JSON.parse(body))
      response.writeHead(status, { 'content-type': 'application/json' })
      response.end(JSON.stringify(sentence === undefined ? accepted : { error: sentence }))
    })
  })
  servers.push(server)
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as { port: number }
      resolve({ url: `http://127.0.0.1:${String(port)}`, seen })
    })
  })
}

function fakeWorker(): RunningWorker & { stopped: () => number } {
  let stops = 0
  return {
    url: 'http://127.0.0.1:5999',
    exited: new Promise(() => undefined),
    stop: () => {
      stops += 1
      return Promise.resolve()
    },
    stopped: () => stops,
  }
}

interface Heard {
  out: string[]
  err: string[]
}

const ioOf = (root: string, heard: Heard) => ({
  cwd: root,
  out: (line: string) => heard.out.push(line),
  err: (line: string) => heard.err.push(line),
})

void test('AC-16: the landed set gives each plan with the sha256 of its file', () => {
  const root = projectWith({ 'refund.json': example, 'notes.txt': 'x' })
  const landed = readLandedPlans(root)
  assert.equal(landed.plans.length, 1)
  assert.equal(landed.digests.refund?.length, 64)
})

void test('AC-20: a plan that is no plan, bad JSON or no file at all stops the set', () => {
  assert.throws(() => readLandedPlans(projectWith({ 'a.json': '{nope' })), /not valid JSON/)
  assert.throws(() => readLandedPlans(projectWith({ 'a.json': '{}' })), /not a valid plan/)
  assert.throws(() => readLandedPlans(projectWith({})), /holds no plan/)
})

const stageOf = async (
  root: string,
  worker: RunningWorker,
  answer: { status: number; sentence?: string; body?: object },
) => {
  const guard = await guardAnswering(answer.status, answer.sentence, answer.body)
  const heard: Heard = { out: [], err: [] }
  const taken: RunningWorker[] = []
  const generations: number[] = []
  return {
    guard,
    heard,
    taken,
    generations,
    stage: {
      root,
      guardUrl: guard.url,
      samples: join(root, 'samples'),
      io: ioOf(root, heard),
      start: () => Promise.resolve(worker),
      onSwapped: (running: RunningWorker, generation: number) => {
        taken.push(running)
        generations.push(generation)
      },
    },
  }
}

void test('AC-18: an accepted swap names the worker and digests, and keeps the worker', async () => {
  const worker = fakeWorker()
  const root = projectWith({ 'refund.json': example })
  const { guard, heard, taken, generations, stage } = await stageOf(root, worker, {
    status: 200,
    body: { generation: 3 },
  })
  assert.equal(await nextWorker(stage), 'done')
  assert.deepEqual(taken, [worker])
  assert.deepEqual(generations, [3])
  assert.equal(worker.stopped(), 0)
  const body = guard.seen[0] as { worker: string; digests: Record<string, string> }
  assert.equal(body.worker, worker.url)
  assert.equal(body.digests.refund?.length, 64)
  assert.ok(heard.out.some((line) => line.startsWith('Rebuilt:')))
})

void test('AC-20: a 409 stops the new worker and asks the next tick to try again', async () => {
  const worker = fakeWorker()
  const root = projectWith({ 'refund.json': example })
  const { heard, taken, stage } = await stageOf(root, worker, {
    status: 409,
    sentence: 'the plan files changed',
  })
  assert.equal(await nextWorker(stage), 'again')
  assert.deepEqual(taken, [])
  assert.equal(worker.stopped(), 1)
  assert.deepEqual(heard.err, [])
})

void test('FR-20: samples that cannot be written after a landed swap say so, and never did not land', async () => {
  const worker = fakeWorker()
  const root = projectWith({ 'refund.json': example })
  const { heard, generations, stage } = await stageOf(root, worker, {
    status: 200,
    body: { generation: 3 },
  })
  const blocked = join(root, 'a-file')
  writeFileSync(blocked, '')
  assert.equal(await nextWorker({ ...stage, samples: blocked }, true), 'done')
  assert.deepEqual(generations, [3])
  assert.equal(heard.err.length, 1)
  assert.match(heard.err[0] ?? '', /landed.*samples could not be written/)
  assert.doesNotMatch(heard.err[0] ?? '', /did not land/)
})

void test('FR-20: the last 409 says the guard sentence once and waits for the next landing', async () => {
  const worker = fakeWorker()
  const root = projectWith({ 'refund.json': example })
  const { heard, taken, stage } = await stageOf(root, worker, {
    status: 409,
    sentence: 'a.json and b.json both declare the agent refund, keep one of them',
  })
  assert.equal(await nextWorker(stage, true), 'done')
  assert.deepEqual(taken, [])
  assert.equal(worker.stopped(), 1)
  assert.equal(heard.err.length, 1)
  assert.match(heard.err[0] ?? '', /did not land.*both declare the agent refund/)
})

void test('AC-20: any other refusal keeps the old pair and says so in one sentence', async () => {
  const worker = fakeWorker()
  const root = projectWith({ 'refund.json': example })
  const { heard, taken, stage } = await stageOf(root, worker, {
    status: 400,
    sentence: 'a new worker must be local',
  })
  assert.equal(await nextWorker(stage), 'done')
  assert.deepEqual(taken, [])
  assert.equal(worker.stopped(), 1)
  assert.equal(heard.err.length, 1)
  assert.match(heard.err[0] ?? '', /did not land.*a new worker must be local/)
})

void test('AC-20: a worker that will not start keeps the old pair and says so', async () => {
  const root = projectWith({ 'refund.json': example })
  const { heard, stage } = await stageOf(root, fakeWorker(), { status: 200 })
  const failing = {
    ...stage,
    start: () => Promise.reject(new Error('the project will not load\nat a stack line')),
  }
  assert.equal(await nextWorker(failing), 'done')
  assert.match(heard.err[0] ?? '', /did not land.*the project will not load\./)
  assert.ok(!(heard.err[0] ?? '').includes('stack line'))
})

void test('AC-20: a guard that cannot be reached stops the new worker', async () => {
  const worker = fakeWorker()
  const root = projectWith({ 'refund.json': example })
  const { heard, stage } = await stageOf(root, worker, { status: 200 })
  const gone = { ...stage, guardUrl: 'http://127.0.0.1:1' }
  assert.equal(await nextWorker(gone), 'done')
  assert.equal(worker.stopped(), 1)
  assert.equal(heard.err.length, 1)
})

const withSamples = (): { root: string; folder: string } => {
  const root = projectWith({ 'refund.json': example })
  mkdirSync(join(root, 'app/agents/one'), { recursive: true })
  writeFileSync(join(root, 'app/agents/one/agent.yaml'), 'name: one\n')
  writeFileSync(join(root, 'app/agents/one/samples.json'), '[{"id":"new"}]')
  const folder = join(root, 'samples')
  mkdirSync(folder, { recursive: true })
  writeFileSync(join(folder, 'one.json'), '[{"id":"old"}]')
  writeFileSync(join(folder, 'gone.json'), '[{"id":"removed"}]')
  return { root, folder }
}

void test('FR-20: a rebuild the guard refuses leaves the samples Play sends as they were', async () => {
  const { root, folder } = withSamples()
  const { stage } = await stageOf(root, fakeWorker(), { status: 400, sentence: 'no' })
  assert.equal(await nextWorker(stage), 'done')
  assert.equal(readFileSync(join(folder, 'one.json'), 'utf8'), '[{"id":"old"}]')
  assert.ok(existsSync(join(folder, 'gone.json')))
})

void test('FR-11: an accepted swap writes the samples and clears one no longer in the project', async () => {
  const { root, folder } = withSamples()
  const { stage } = await stageOf(root, fakeWorker(), { status: 200, body: { generation: 1 } })
  assert.equal(await nextWorker(stage), 'done')
  assert.equal(readFileSync(join(folder, 'one.json'), 'utf8'), '[{"id":"new"}]')
  assert.ok(!existsSync(join(folder, 'gone.json')))
})
