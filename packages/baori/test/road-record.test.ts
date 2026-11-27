import assert from 'node:assert/strict'
import { statSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { policySendCommand, policySendFlagsOf } from '../src/cli/policy/send-command.js'
import { readServerRecord } from '../src/road/record.js'
import { serverRecordPath } from '../src/seams/road.js'
import { keep } from './cli-support.js'
import { bundleOf, noCi, runtime, scratchProject } from './egret/policy-send-support.js'

const fixedNow = (): Date => new Date('2026-11-26T10:00:00.000Z')

// @obligation UE-19
void test('UE-19: the first successful policy:send --to records the server with the policy digest sent, 0600 under .baori/local', async () => {
  const scratch = scratchProject()
  const server = await runtime([[201, JSON.stringify({ policy_digest: scratch.policy })]])
  try {
    await bundleOf(scratch)
    const io = keep(scratch.root)
    const flags = policySendFlagsOf(['--to', server.address])
    assert.equal(await policySendCommand(flags, io, { env: noCi, clock: fixedNow }), 0)
    assert.deepEqual(await readServerRecord(scratch.root), {
      origin: server.address,
      policyDigest: scratch.policy,
      recordedAt: '2026-11-26T10:00:00.000Z',
    })
    assert.equal(statSync(join(scratch.root, serverRecordPath)).mode & 0o777, 0o600)
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation UE-19
// @obligation AC-27
void test('UE-19: no server record is written for an http non-localhost origin, a redirect, or a reply that does not prove the sent digest', async () => {
  const scratch = scratchProject()
  const other = `sha256:${'f'.repeat(64)}`
  const server = await runtime([
    [201, '{}'],
    [201, JSON.stringify({ policy_digest: other })],
    [403, JSON.stringify({ code: 'signer-not-trusted', sentence: 'No.' })],
  ])
  try {
    await bundleOf(scratch)
    const io = keep(scratch.root)
    const to = (address: string) => policySendFlagsOf(['--to', address])
    await assert.rejects(policySendCommand(to('http://runtime.example.test'), io, { env: noCi }), {
      code: 'policy-send-insecure',
    })
    await policySendCommand(to(server.address), io, { env: noCi })
    await policySendCommand(to(server.address), io, { env: noCi })
    await assert.rejects(policySendCommand(to(server.address), io, { env: noCi }))
    const redirecting = (): Promise<Response> =>
      Promise.reject(
        Object.assign(new TypeError('fetch failed'), { cause: new Error('unexpected redirect') }),
      )
    await assert.rejects(
      policySendCommand(to(server.address), io, { env: noCi, fetch: redirecting }),
      { code: 'policy-send-refused' },
    )
    assert.equal(await readServerRecord(scratch.root), undefined)
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation UE-19
void test('UE-19: a reply naming the digest in the baori-policy-digest header also proves it', async () => {
  const scratch = scratchProject()
  try {
    await bundleOf(scratch)
    const io = keep(scratch.root)
    const fetch = (): Promise<Response> =>
      Promise.resolve(
        new Response('{}', { status: 200, headers: { 'baori-policy-digest': scratch.policy } }),
      )
    await policySendCommand(policySendFlagsOf(['--to', 'http://127.0.0.1:9']), io, {
      env: noCi,
      fetch,
    })
    assert.equal((await readServerRecord(scratch.root))?.policyDigest, scratch.policy)
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
void test('UE-19: policy:send records the server id the reply names in baori-server, and no id that is not one', async () => {
  const scratch = scratchProject()
  const id = '5e'.repeat(32)
  const proved = JSON.stringify({ policy_digest: scratch.policy })
  const server = await runtime([
    [201, proved, { 'baori-server': id }],
    [201, proved, { 'baori-server': 'not an id' }],
  ])
  try {
    await bundleOf(scratch)
    const io = keep(scratch.root)
    const flags = policySendFlagsOf(['--to', server.address])
    await policySendCommand(flags, io, { env: noCi, clock: fixedNow })
    assert.equal((await readServerRecord(scratch.root))?.server, id)
    await policySendCommand(flags, io, { env: noCi, clock: fixedNow })
    const record = await readServerRecord(scratch.root)
    assert.ok(record !== undefined)
    assert.equal(record.policyDigest, scratch.policy)
    assert.equal(record.server, undefined)
  } finally {
    await server.close()
    scratch.drop()
  }
})
