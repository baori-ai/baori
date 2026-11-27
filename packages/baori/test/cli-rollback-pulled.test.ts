import assert from 'node:assert/strict'
import { test } from 'node:test'

import { envelopeOfBundle } from '@baori/contract/signing'

import { rollbackCommand } from '../src/cli/rollback/rollback-command.js'
import { runCommand } from './road/pull-support.js'
import type { Logged, Reply } from './road/road-support.js'

const newer = `sha256:${'11'.repeat(32)}`
const older = `sha256:${'22'.repeat(32)}`
const oldest = `sha256:${'33'.repeat(32)}`
const approved = [
  { digest: newer, approved_at: '2026-11-25T10:00:00Z', serving: true },
  { digest: older, approved_at: '2026-11-24T10:00:00Z', serving: false },
  { digest: oldest, approved_at: '2026-11-23T10:00:00Z', serving: false },
]

const pulledOlder = [
  approved[0],
  { ...approved[1], pulled_at: '2026-11-25T12:00:00Z' },
  approved[2],
]
const listing =
  (releases: readonly unknown[], put: Reply = { status: 201 }) =>
  (request: Logged): Reply =>
    request.method === 'GET' ? { status: 200, body: { releases } } : put
const run = (args: readonly string[], answer: (request: Logged) => Reply) =>
  runCommand(rollbackCommand, args, { answer })

void test('EF-14T: rollback never offers a pulled release and signs expires_at five minutes on', async () => {
  const r = await run([], listing(pulledOlder))
  try {
    await r.done
    assert.ok(r.io.lines.some((line) => line.includes(`back to release ${oldest}`)))
    assert.ok(!r.io.lines.some((line) => line.includes(older)))
    const [put] = r.network.log.filter((one) => one.method === 'PUT')
    assert.ok(put)
    const { payload } = envelopeOfBundle(Buffer.from(put.body as Uint8Array)) as {
      payload: string
    }
    const body = JSON.parse(Buffer.from(payload, 'base64').toString('utf8')) as Record<
      string,
      unknown
    >
    assert.equal(body.expires_at, '2026-11-26T10:05:00Z')
    assert.equal(body.serving_release_digest, newer)
  } finally {
    r.drop()
  }
})

void test('EF-14T: rollback --to a pulled release is refused locally with rollback-target-pulled and no prompt', async () => {
  const r = await run(['--to', older], listing(pulledOlder))
  try {
    await assert.rejects(r.done, {
      code: 'rollback-target-pulled',
      message: 'Pick another release; this one was pulled and never serves again.',
    })
    assert.equal(r.scopes.length, 0)
    assert.equal(r.network.log.filter((one) => one.method === 'PUT').length, 0)
  } finally {
    r.drop()
  }
})

void test('EF-14T: an expired rollback request tells the person to run rollback again', async () => {
  const r = await run(
    [],
    listing(approved, { status: 403, body: { code: 'rollback-expired', sentence: 'x' } }),
  )
  try {
    await assert.rejects(r.done, {
      serverCode: 'rollback-expired',
      message: 'Run baori rollback again; this request expired.',
    })
  } finally {
    r.drop()
  }
})
