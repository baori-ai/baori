import assert from 'node:assert/strict'
import { test } from 'node:test'

import { envelopeOfBundle } from '@baori/contract/signing'

import { pullCommand } from '../src/cli/pull/pull-command.js'
import { pullFlagsOf } from '../src/cli/pull/pull-flags.js'
import { runCommand } from './road/pull-support.js'
import { origin, policyDigest, type Logged, type Reply } from './road/road-support.js'

const newer = `sha256:${'11'.repeat(32)}`
const older = `sha256:${'22'.repeat(32)}`
const approved = [
  { digest: newer, approved_at: '2026-11-25T10:00:00Z', serving: true },
  { digest: older, approved_at: '2026-11-24T10:00:00Z', serving: false },
]

const listing =
  (releases: readonly unknown[], put: Reply = { status: 201, body: {} }) =>
  (request: Logged): Reply =>
    request.method === 'GET' ? { status: 200, body: { releases } } : put

const run = (args: readonly string[], answer: (request: Logged) => Reply, cancel = false) =>
  runCommand(pullCommand, args, { answer, cancel })

void test('EF-14T: baori pull signs one strict pull with expires_at and the serving digest, and prints the outcome', async () => {
  const r = await run(['--env', 'qa', older], listing(approved))
  try {
    assert.equal(await r.done, 0)
    assert.deepEqual(r.scopes, ['strict'])
    const [put] = r.network.log.filter((one) => one.method === 'PUT')
    assert.ok(put)
    assert.equal(put.url, `${origin}/_baori/v1/releases/${older}/pull`)
    const payload = (envelopeOfBundle(Buffer.from(put.body as Uint8Array)) as { payload: string })
      .payload
    assert.deepEqual(JSON.parse(Buffer.from(payload, 'base64').toString('utf8')), {
      environment: 'qa',
      release_digest: older,
      serving_release_digest: newer,
      issued_at: '2026-11-26T10:00:00Z',
      expires_at: '2026-11-26T10:05:00Z',
      policy_digest: policyDigest,
      contract_version: '1',
    })
    assert.match(r.io.lines.at(-1) ?? '', /is pulled in qa and never serves again/u)
  } finally {
    r.drop()
  }
})

void test('EF-14T: pulling the serving release is refused locally with pull-serving-release, no prompt, nothing sent', async () => {
  const r = await run([newer], listing(approved))
  try {
    await assert.rejects(r.done, {
      code: 'pull-serving-release',
      message: 'This release is serving now. Roll back or release another one first, then pull it.',
    })
    assert.equal(r.scopes.length, 0)
    assert.equal(r.network.log.filter((one) => one.method === 'PUT').length, 0)
  } finally {
    r.drop()
  }
})

void test('EF-14T: a cancelled prompt leaves the release unpulled with a plain sentence, and an expired pull says run again', async () => {
  const cancelled = await run([older], listing(approved), true)
  try {
    await assert.rejects(
      cancelled.done,
      /The pull was cancelled\. Release sha256:2+ is not pulled\./u,
    )
    assert.equal(cancelled.network.log.filter((one) => one.method === 'PUT').length, 0)
  } finally {
    cancelled.drop()
  }
  const expired = await run(
    [older],
    listing(approved, { status: 403, body: { code: 'pull-expired', sentence: 'x' } }),
  )
  try {
    await assert.rejects(expired.done, {
      serverCode: 'pull-expired',
      message: 'Run baori pull again; this request expired.',
    })
  } finally {
    expired.drop()
  }
})

void test('EF-14T: an unknown release is refused and the flags take one digest and an optional environment', async () => {
  const r = await run([`sha256:${'44'.repeat(32)}`], listing(approved))
  try {
    await assert.rejects(r.done, { code: 'pull-unknown-release' })
  } finally {
    r.drop()
  }
  assert.deepEqual(pullFlagsOf([older]), { environment: 'production', releaseDigest: older })
  assert.deepEqual(pullFlagsOf(['--env', 'qa', older]), { environment: 'qa', releaseDigest: older })
  assert.throws(() => pullFlagsOf([]), /Name one release digest/u)
  assert.throws(() => pullFlagsOf([older, newer]), /Name one release digest/u)
  assert.throws(() => pullFlagsOf(['--yes', older]), /Unknown option '--yes'/u)
})
