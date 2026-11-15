import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { RunningWorker } from '../src/worker/index.js'
import { context, post, startShop } from './worker-support.js'

const canaries = {
  BAORI_MEMORY_KEY: 'canary-guard-key-6c1d',
  GOOGLE_WORKSPACE_CLIENT_SECRET: 'canary-client-secret-2b7e',
  GOOGLE_WORKSPACE_ACCESS_TOKEN: 'canary-access-token-9f3a',
  GOOGLE_WORKSPACE_REFRESH_TOKEN: 'canary-refresh-token-41d0',
}
const workspace = { GOOGLE_WORKSPACE_CLIENT_ID: 'canary-workspace-client-id-8c5e' }
const zendesk = {
  ZENDESK_CLIENT_ID: 'canary-zendesk-client-id-5a2c',
  ZENDESK_CLIENT_SECRET: 'canary-zendesk-client-secret-8e1f',
  ZENDESK_WEBHOOK_SECRET: 'canary-zendesk-webhook-secret-3d7b',
  ZENDESK_ACCESS_TOKEN: 'canary-zendesk-access-token-6c4a',
  ZENDESK_REFRESH_TOKEN: 'canary-zendesk-refresh-token-0f9e',
}
const hubspot = {
  HUBSPOT_CLIENT_ID: 'canary-hubspot-client-id-2f8a',
  HUBSPOT_CLIENT_SECRET: 'canary-hubspot-client-secret-7b3c',
  HUBSPOT_ACCESS_TOKEN: 'canary-hubspot-access-token-4e9d',
  HUBSPOT_REFRESH_TOKEN: 'canary-hubspot-refresh-token-1a6f',
}
let worker: RunningWorker

before(async () => {
  Object.assign(process.env, canaries, workspace, zendesk, hubspot)
  worker = await startShop()
})

after(async () => {
  await worker.stop()
  for (const key of Object.keys({ ...canaries, ...workspace, ...zendesk, ...hubspot }))
    Reflect.deleteProperty(process.env, key)
})

void test('AC-12: a step in the sealed child sees no token and no guard key, whatever the parent holds', async () => {
  const raw = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const output = raw.json.output as { env: Record<string, unknown>; tmpdir: string }
  assert.deepEqual(output.env, { TMPDIR: output.tmpdir })
  const told = JSON.stringify(raw.json)
  for (const value of Object.values(canaries)) assert.equal(told.includes(value), false)
})

void test('AC-31: the sealed child sees none of the planted Zendesk client secret, tokens or webhook secret', async () => {
  const raw = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const output = raw.json.output as { env: Record<string, unknown> }
  assert.deepEqual(Object.keys(output.env), ['TMPDIR'])
  const told = JSON.stringify(raw.json)
  for (const value of Object.values(zendesk)) assert.equal(told.includes(value), false, value)
})

void test('AC-19: the sealed child sees none of the planted HubSpot client secret or tokens', async () => {
  const raw = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const output = raw.json.output as { env: Record<string, unknown> }
  assert.deepEqual(Object.keys(output.env), ['TMPDIR'])
  const told = JSON.stringify(raw.json)
  for (const value of Object.values(hubspot)) assert.equal(told.includes(value), false, value)
})

void test('AC-12: the sealed child sees none of the planted Google Workspace client id, client secret or tokens', async () => {
  const raw = await post(worker, '/execute', { path: 'reports', input: {}, context })
  const output = raw.json.output as { env: Record<string, unknown> }
  assert.deepEqual(Object.keys(output.env), ['TMPDIR'])
  const told = JSON.stringify(raw.json)
  for (const value of [...Object.values(canaries), ...Object.values(workspace)]) {
    assert.equal(told.includes(value), false, value)
  }
})
