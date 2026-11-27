import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { createServer, request, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { framework, requireFreshDist, type RunningWorker } from './worker-harness.js'

const repo = fileURLToPath(new URL('..', import.meta.url))
const runtime = join(repo, 'runtime')
const fixture = fileURLToPath(new URL('./__fixtures__/sealed-shop/', import.meta.url))
const maxOutput = 16 * 1024 * 1024

const counted: Record<string, number> = {}
let refund: RunningWorker
let failures: RunningWorker
let proxy: Server
let proxyUrl = ''

/** A counting proxy between the Client and the worker: proof the real worker heard each row. */
function startProxy(target: URL): Promise<Server> {
  const server = createServer((incoming, outgoing) => {
    const path = incoming.url ?? ''
    counted[path] = (counted[path] ?? 0) + 1
    const forward = request(
      {
        host: target.hostname,
        port: target.port,
        method: incoming.method,
        path,
        headers: incoming.headers,
      },
      (answer) => {
        outgoing.writeHead(answer.statusCode ?? 500, answer.headers)
        answer.pipe(outgoing)
      },
    )
    incoming.pipe(forward)
  })
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => {
      resolve(server)
    })
  })
}

interface GoRun {
  readonly failed: boolean
  readonly output: string
}

function goTest(name: string, env: Record<string, string>): Promise<GoRun> {
  const args = ['test', '-count=1', '-v', `-run=^${name}$`, './internal/worker']
  return new Promise((resolve) => {
    execFile(
      'go',
      args,
      { cwd: runtime, maxBuffer: maxOutput, env: { ...process.env, ...env } },
      (error, stdout, stderr) => {
        resolve({ failed: error !== null, output: stdout + stderr })
      },
    )
  })
}

const passedSubtests = (output: string): string[] =>
  output
    .split('\n')
    .filter((line) => /^\s+--- PASS: /.test(line))
    .map((line) => line.trim())

before(async () => {
  requireFreshDist()
  const { compileAgent, startWorker } = await framework()
  const root = join(repo, 'examples', 'acme-shop', 'agents')
  refund = await startWorker({ root, plan: await compileAgent({ root, agent: 'refund' }), port: 0 })
  const plan = await compileAgent({ root: fixture, agent: 'failures' })
  failures = await startWorker({ root: fixture, plan, port: 0 })
  proxy = await startProxy(new URL(refund.url))
  proxyUrl = `http://127.0.0.1:${String((proxy.address() as AddressInfo).port)}`
})

after(async () => {
  proxy.closeAllConnections()
  proxy.close()
  await refund.stop()
  await failures.stop()
})

void test('AC-41: the conformance table passes on the real worker, uncached, with its exact rows and requests', async () => {
  const { failed, output } = await goTest('TestConformanceTable', { BAORI_WORKER_URL: proxyUrl })
  assert.equal(failed, false, output)
  assert.doesNotMatch(output, /no tests to run|\(cached\)/)
  assert.equal(passedSubtests(output).length, 11, output)
  assert.deepEqual(counted, {
    '/health': 1,
    '/map': 2,
    '/condition': 2,
    '/execute': 2,
    '/fake': 1,
    '/output': 2,
    '/reconcile': 1,
  })
})

void test('AC-42: every failure row classifies as stated through the real Client on a real project', async () => {
  const { compileAgent, startWorker } = await framework()
  const plan = await compileAgent({ root: fixture, agent: 'failures' })
  const dead = await startWorker({ root: fixture, plan, port: 0 })
  const killed = await fetch(`${dead.url}/execute`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ agent: 'failures', path: 'exits', input: {}, context: {} }),
  })
  assert.equal(killed.status, 500)
  const stopped = await startWorker({ root: fixture, plan, port: 0 })
  await stopped.stop()
  const { failed, output } = await goTest('TestConformanceFailures', {
    BAORI_FAILURES_URL: failures.url,
    BAORI_DEAD_WORKER_URL: dead.url,
    BAORI_STOPPED_WORKER_URL: stopped.url,
  })
  await dead.stop()
  assert.equal(failed, false, output)
  assert.doesNotMatch(output, /no tests to run|\(cached\)/)
  assert.equal(passedSubtests(output).length, 9, output)
})
