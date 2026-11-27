import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { digestOf, envelopeOfBundle, keySigner } from '@baori/contract/signing'

import {
  removeLimitsCommand,
  removeLimitsFlagsOf,
} from '../src/cli/policy/remove-limits-command.js'
import { keep } from './cli-support.js'

const fixturePath = join(
  import.meta.dirname,
  '..',
  '..',
  'signer',
  'test',
  'fixtures',
  'remove-limits.json',
)
const fixture = JSON.parse(readFileSync(fixturePath, 'utf8')) as {
  issued_at: string
  previous_policy: string
  next_policy: string
}
const pair = generateKeyPairSync('ec', { namedCurve: 'prime256v1' })
const signer = keySigner({
  keyid: digestOf(pair.publicKey.export({ type: 'spki', format: 'der' })),
  scheme: 'ecdsa-p256-sha256',
  privateKey: pair.privateKey,
})
const project = (): string => {
  const root = mkdtempSync(join(tmpdir(), 'baori-remove-limits-'))
  mkdirSync(join(root, '.baori/trust'), { recursive: true })
  writeFileSync(join(root, '.baori/trust/trust-policy.json'), fixture.previous_policy)
  return root
}

interface Seen {
  url: string
  body: Uint8Array
}

/** A fetch that records each call and answers with one status. */
const replying = (status: number): { call: typeof fetch; seen: Seen[] } => {
  const seen: Seen[] = []
  const call = ((url: string, init: RequestInit) => {
    seen.push({ url, body: init.body as Uint8Array })
    return Promise.resolve(new Response('{}', { status }))
  }) as unknown as typeof fetch
  return { call, seen }
}

const flags = removeLimitsFlagsOf(['--to', 'https://runtime.acme.test'])

void test('EF-13: policy:remove-limits signs the fixture change once and sends it, held for confirmation', async () => {
  const root = project()
  const runtime = replying(202)
  try {
    const io = keep(root)
    const code = await removeLimitsCommand(flags, io, {
      env: {},
      signer: () => Promise.resolve(signer),
      fetch: runtime.call,
      clock: () => new Date(fixture.issued_at),
    })
    assert.equal(code, 0)
    const [sent] = runtime.seen
    assert.ok(sent)
    const envelope = envelopeOfBundle(Buffer.from(sent.body))
    assert.equal(Buffer.from(envelope.payload, 'base64').toString('utf8'), fixture.next_policy)
    assert.equal(envelope.signatures.length, 1)
    const digest = digestOf(Buffer.from(fixture.next_policy))
    assert.equal(sent.url, `https://runtime.acme.test/_baori/v1/policies/${digest}`)
    assert.match(io.lines.join('\n'), /Confirm it on .*widening.* the limits stay/u)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('EF-13: a refusal or a policy without limits changes nothing', async () => {
  const root = project()
  try {
    const io = keep(root)
    await assert.rejects(
      removeLimitsCommand(flags, io, {
        env: {},
        signer: () => Promise.resolve(signer),
        fetch: replying(409).call,
        clock: () => new Date(fixture.issued_at),
      }),
    )
    const file = join(root, '.baori/trust/trust-policy.json')
    assert.equal(readFileSync(file, 'utf8'), fixture.previous_policy)
    const none = JSON.parse(fixture.previous_policy) as Record<string, unknown>
    delete none.limits
    writeFileSync(file, JSON.stringify(none))
    const runtime = replying(201)
    await assert.rejects(
      removeLimitsCommand(flags, io, {
        env: {},
        signer: () => Promise.resolve(signer),
        fetch: runtime.call,
      }),
      /no plan limits/u,
    )
    assert.equal(runtime.seen.length, 0)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('EF-13: policy:remove-limits needs --to and is refused in CI', async () => {
  assert.throws(() => removeLimitsFlagsOf([]), /needs --to/u)
  const root = project()
  try {
    await assert.rejects(removeLimitsCommand(flags, keep(root), { env: { CI: 'true' } }))
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
