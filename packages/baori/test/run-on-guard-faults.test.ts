// @obligation AC-129
import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { test } from 'node:test'

import { runOn } from '../src/cli/test/run-on-guard.js'

/** Starts a run at a guard that answers every start with one status. */
async function startedAt(status: number, body = '{"error":"The guard says why."}', name?: string) {
  const server = createServer((_, response) => {
    response.writeHead(status, { 'content-type': 'application/json' })
    response.end(body)
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address() as AddressInfo
  try {
    return await runOn(
      `http://127.0.0.1:${String(port)}`,
      { root: '.', agent: 'refund', input: {}, ...(name === undefined ? {} : { name }) },
      1000,
    )
  } finally {
    server.close()
  }
}

void test('AC-129: a guard that cannot start a run ends the measurement, and never counts as the refusal a case expects', async () => {
  for (const status of [401, 403, 429, 500, 503])
    await assert.rejects(
      startedAt(status),
      new RegExp(
        `could not start a run of refund: it answered ${String(status)}, The guard says why\\.\\.? That is no refusal`,
        'u',
      ),
    )
  await assert.rejects(startedAt(502, 'no json'), /it answered 502\. That is no refusal/u)
  for (const status of [404, 409, 422]) assert.equal((await startedAt(status)).refused, true)
})

void test('AC-129: an input the schema refuses is a broken case and never the refusal of the agent', async () => {
  const why = '{"error":"the input does not match the schema: /size must be a number"}'
  await assert.rejects(
    startedAt(400, why, 'wrong-size'),
    /^BuildError.*The case wrong-size cannot run: its input is not one refund takes: the input does not match the schema: \/size must be a number\. The agent never ran/u,
  )
  await assert.rejects(
    startedAt(400, 'no json'),
    /The case under test cannot run: its input is not one refund takes\. The/u,
  )
})

void test('AC-129: a plan the guard will not run is a project that is not set up, and never the refusal of the agent', async () => {
  const why =
    '{"error":"the plan is refused: step remember needs BAORI_MEMORY_KEY","code":"plan_refused"}'
  await assert.rejects(
    startedAt(422, why),
    /could not start a run of refund: it answered 422, the plan is refused: step remember needs BAORI_MEMORY_KEY\. That is no refusal by the agent, so nothing was scored\. Correct what it names/u,
  )
  const ofTheAgent = '{"error":"the agent takes no such work","code":"not_mine"}'
  assert.equal((await startedAt(422, ofTheAgent)).refused, true)
})
