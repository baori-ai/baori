import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop } from './worker-support.js'

const canaries = {
  BAORI_MEMORY_KEY: 'canary-guard-key-6c1d',
  CALENDAR_CLIENT_SECRET: 'canary-client-secret-2b7e',
  CALENDAR_ACCESS_TOKEN: 'canary-access-token-9f3a',
  CALENDAR_REFRESH_TOKEN: 'canary-refresh-token-41d0',
}
let worker: RunningWorker

before(async () => {
  Object.assign(process.env, canaries)
  worker = await startShop()
})

after(async () => {
  await worker.stop()
  for (const key of Object.keys(canaries)) Reflect.deleteProperty(process.env, key)
})

void test('AC-12: a step in the sealed child sees no token and no guard key, whatever the parent holds', async () => {
  const raw = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const output = raw.json.output as { env: Record<string, unknown>; tmpdir: string }
  assert.deepEqual(output.env, { TMPDIR: output.tmpdir })
  const told = JSON.stringify(raw.json)
  for (const value of Object.values(canaries)) assert.equal(told.includes(value), false)
})
