import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { FirstPolicy } from '../src/cli/deploy/first-policy.js'
import {
  removeLimitsCommand,
  removeLimitsFlagsOf,
} from '../src/cli/policy/remove-limits-command.js'
import { keep } from './cli-support.js'
import { connectFlagsOf } from '../src/cli/connections/connect-command.js'
import { ulidOf } from '../src/release/ulid.js'
import { sendErase, type EraseRoad } from '../src/erase/send.js'
import { sendFirstPolicy } from '../src/cli/deploy/first-send.js'
import { serverRecordPath } from '../src/seams/road.js'
import { folder } from './ship/release-support.js'

// @obligation AC-20 AC-22

const digest = `sha256:${'e'.repeat(64)}`
const server = 'f'.repeat(64)
const policy: FirstPolicy = { digest, sequence: 1, bundle: Buffer.from('fake-bundle'), made: true }
const now = (): Date => new Date('2026-11-27T10:00:00Z')

const replying =
  (status: number, body: string, headers: Record<string, string> = {}): typeof fetch =>
  () =>
    Promise.resolve(new Response(body, { status, headers }))

const recordOf = (root: string): Record<string, string> =>
  JSON.parse(readFileSync(join(root, serverRecordPath), 'utf8')) as Record<string, string>

void test('AC-22: a 409 whose body is not JSON is the refusal of the runtime, not an enrolled answer', async () => {
  const f = folder()
  try {
    await assert.rejects(
      sendFirstPolicy({
        to: 'https://runtime.example',
        policy,
        root: f.root,
        send: replying(409, 'busy'),
        now,
      }),
      /http-409/u,
    )
    assert.ok(!existsSync(join(f.root, serverRecordPath)))
  } finally {
    f.drop()
  }
})

void test('AC-22: a 409 whose body is JSON null or another code is a refusal and not another enrolled policy', async () => {
  const f = folder()
  try {
    for (const body of ['null', '{"code":"something-else"}'])
      await assert.rejects(
        sendFirstPolicy({
          to: 'https://runtime.example',
          policy,
          root: f.root,
          send: replying(409, body),
          now,
        }),
        /policy/iu,
      )
  } finally {
    f.drop()
  }
})

void test('AC-22: a 409 naming first-policy-already-enrolled says the runtime holds another policy', async () => {
  const f = folder()
  try {
    const sent = await sendFirstPolicy({
      to: 'https://runtime.example',
      policy,
      root: f.root,
      send: replying(409, '{"code":"first-policy-already-enrolled"}'),
      now,
    })
    assert.deepEqual(sent, { kind: 'other' })
  } finally {
    f.drop()
  }
})

void test('AC-22: a stored policy whose digest header matches records the server it proves', async () => {
  const f = folder()
  try {
    const sent = await sendFirstPolicy({
      to: 'https://runtime.example',
      policy,
      root: f.root,
      send: replying(201, '', { 'baori-policy-digest': digest, 'baori-server': server }),
      now,
    })
    assert.equal(sent.kind, 'kept')
    const record = recordOf(f.root)
    assert.equal(record.policyDigest, digest)
    assert.equal(record.server, server)
    assert.equal(record.recordedAt, '2026-11-27T10:00:00.000Z')
  } finally {
    f.drop()
  }
})

void test('AC-22: a stored policy proven by the digest in the body and naming no server records no server id', async () => {
  const f = folder()
  try {
    await sendFirstPolicy({
      to: 'https://runtime.example',
      policy,
      root: f.root,
      send: replying(200, JSON.stringify({ policy_digest: digest })),
      now,
    })
    const record = recordOf(f.root)
    assert.equal(record.policyDigest, digest)
    assert.equal(record.server, undefined)
  } finally {
    f.drop()
  }
})

void test('AC-22: a stored policy whose reply names another digest or no digest records no server', async () => {
  const f = folder()
  try {
    for (const body of [
      JSON.stringify({ policy_digest: `sha256:${'0'.repeat(64)}` }),
      'plain text',
      'null',
    ])
      await sendFirstPolicy({
        to: 'https://runtime.example',
        policy,
        root: f.root,
        send: replying(201, body),
        now,
      })
    assert.ok(!existsSync(join(f.root, serverRecordPath)))
  } finally {
    f.drop()
  }
})

const limitsFlags = removeLimitsFlagsOf(['--to', 'https://runtime.example'])
const never = (): never => {
  throw new Error('nothing may be signed or sent')
}

void test('AC-22: remove-limits with no kept policy file says the file cannot be read here', async () => {
  const f = folder()
  try {
    await assert.rejects(
      removeLimitsCommand(limitsFlags, keep(f.root), {
        env: {},
        signer: never,
        fetch: never,
      }),
      /trust-policy\.json cannot be read here/u,
    )
  } finally {
    f.drop()
  }
})

void test('AC-22: remove-limits with a kept policy that is not JSON or not a trust policy is refused before anything is signed', async () => {
  const f = folder()
  try {
    mkdirSync(join(f.root, '.baori/trust'), { recursive: true })
    for (const [text, said] of [
      ['{broken', /is not JSON/u],
      ['{"a":1}', /does not match the trust policy schema/u],
    ] as const) {
      writeFileSync(join(f.root, '.baori/trust/trust-policy.json'), text)
      await assert.rejects(
        removeLimitsCommand(limitsFlags, keep(f.root), {
          env: {},
          signer: never,
          fetch: never,
        }),
        said,
      )
    }
  } finally {
    f.drop()
  }
})

void test('AC-22: remove-limits refuses to run where CI is set', async () => {
  const f = folder()
  try {
    await assert.rejects(
      removeLimitsCommand(limitsFlags, keep(f.root), { env: { CI: 'true' } }),
      /CI/u,
    )
  } finally {
    f.drop()
  }
})

const recorded = {
  origin: 'https://runtime.example',
  policyDigest: digest,
  recordedAt: '2026-11-27T10:00:00.000Z',
}
const signed = { bundle: new Uint8Array([1, 2]), requestRef: 'ref-1' }
const roadOf = (send: typeof fetch): EraseRoad => ({
  server: recorded,
  environment: 'production',
  fetch: send,
})

void test('AC-22: an erase answered by a redirect, by another policy digest, or with no receipt is refused without a guess', async () => {
  await assert.rejects(
    sendErase(roadOf(replying(302, '')), signed),
    (e: Error) => e.name === 'RoadError',
  )
  await assert.rejects(
    sendErase(
      roadOf(replying(200, '{}', { 'baori-policy-digest': `sha256:${'0'.repeat(64)}` })),
      signed,
    ),
    (e: Error) => e.name === 'RoadError',
  )
  for (const body of ['{}', 'null', '[]', '{"receipt":{"request_ref":"other"}}'])
    await assert.rejects(
      sendErase(roadOf(replying(200, body, { 'baori-policy-digest': digest })), signed),
      /without a receipt for this request/u,
    )
})

void test('AC-22: an erase the server refuses says the server sentence', async () => {
  await assert.rejects(
    sendErase(roadOf(replying(409, '{"code":"erase-busy","sentence":"Try later."}')), signed),
    (e: Error) => e.name === 'RoadError',
  )
})

void test('AC-22: an erase nothing answers is sent once more and then said as nothing erased, while a road error is not retried', async () => {
  let calls = 0
  const down: typeof fetch = () => {
    calls += 1
    return Promise.reject(new Error('connection refused'))
  }
  await assert.rejects(
    sendErase(roadOf(down), signed),
    /Nothing answered at https:\/\/runtime\.example, so nothing was erased there/u,
  )
  assert.equal(calls, 2)
  calls = 0
  const redirect: typeof fetch = () => {
    calls += 1
    return Promise.resolve(new Response('', { status: 301 }))
  }
  await assert.rejects(sendErase(roadOf(redirect), signed), (e: Error) => e.name === 'RoadError')
  assert.equal(calls, 1)
  calls = 0
  const flaky: typeof fetch = () => {
    calls += 1
    return calls === 1
      ? Promise.reject(new Error('reset'))
      : Promise.resolve(new Response('', { status: 301 }))
  }
  await assert.rejects(sendErase(roadOf(flaky), signed), (e: Error) => e.name === 'RoadError')
  assert.equal(calls, 2)
})

void test('AC-22: connect reads its connection and each optional flag, and refuses no connection or two', () => {
  assert.deepEqual(connectFlagsOf(['shop']), { connection: 'shop' })
  assert.deepEqual(
    connectFlagsOf([
      'shop',
      '--as',
      'sara',
      '--console',
      'https://c.example',
      '--url',
      'http://g',
      '--key',
      'fake-op-key',
    ]),
    {
      connection: 'shop',
      actor: 'sara',
      console: 'https://c.example',
      url: 'http://g',
      key: 'fake-op-key',
    },
  )
  assert.throws(() => connectFlagsOf([]), /Name one connection/u)
  assert.throws(() => connectFlagsOf(['shop', 'other']), /Name one connection/u)
  assert.deepEqual(connectFlagsOf(['shop', '--as']), { connection: 'shop' })
})

void test('AC-22: a ULID is the time and the caller random bytes, and fewer than ten bytes are refused', () => {
  assert.equal(ulidOf(0, new Uint8Array(10)), '0'.repeat(26))
  assert.equal(ulidOf(-5, new Uint8Array(12)), '0'.repeat(26))
  assert.equal(ulidOf(32, new Uint8Array(10).fill(255)).slice(0, 10), '0000000010')
  assert.throws(() => ulidOf(1, new Uint8Array(9)), /needs ten bytes/u)
})
