// @obligation AC-129
import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { test } from 'node:test'

import { runOn } from '../src/cli/test/run-on-guard.js'

/** Starts a run at a guard that answers every start with one status. */
async function startedAt(status: number, body = '{"error":"The guard says why."}') {
  const server = createServer((_, response) => {
    response.writeHead(status, { 'content-type': 'application/json' })
    response.end(body)
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address() as AddressInfo
  try {
    return await runOn(
      `http://127.0.0.1:${String(port)}`,
      { root: '.', agent: 'refund', input: {} },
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
  for (const status of [400, 404, 409, 422]) assert.equal((await startedAt(status)).refused, true)
})
