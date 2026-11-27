import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { digestOf, loadTrustedRoot, verifyEnvelope } from '@baori/contract/signing'

import { releaseOver } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { shippedRoot } from '../src/road/trusted-root.js'
import { writeServerRecord } from '../src/road/record.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'
import { testKey } from './release/release-support.js'
import { fakeNetwork, origin, otherDigest, type Logged, type Reply } from './road/road-support.js'

const pem = (der: string): string =>
  `-----BEGIN PUBLIC KEY-----\n${(der.match(/.{1,64}/gu) ?? []).join('\n')}\n-----END PUBLIC KEY-----\n`

const staging = { target: 'source', sign: 'test', environment: 'staging' } as const

/** The id of the connected server, as the connector prints its fingerprint. */
const serverId = '5e'.repeat(32)

async function connect(scratch: Scratch, server: string | null = serverId): Promise<void> {
  await writeServerRecord(scratch.root, {
    origin,
    policyDigest: scratch.policy,
    recordedAt: '2026-11-26T09:00:00.000Z',
    ...(server === null ? {} : { server }),
  })
}

const puts = (log: readonly Logged[]): string[] =>
  log.filter((one) => one.method === 'PUT').map((one) => one.url.slice(origin.length))

const accepting =
  (desired: Reply = { status: 201 }) =>
  (request: Logged): Reply => {
    if (request.method === 'GET') return { status: 200, body: [] }
    return request.url.includes('/desired') ? desired : { status: 201 }
  }

// @obligation UE-19
// @obligation AC-25
void test('UE-19: baori release with a connected server puts the source, then the desired state signed at the release scope', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const network = fakeNetwork(accepting())
    const io = keep(scratch.root)
    const outcome = await releaseOver(staging, io, {
      ...commandSeams(scratch),
      fetch: network.fetch,
    })
    assert.equal(outcome.answer?.status, 201)
    const release = JSON.parse(
      readFileSync(join(scratch.root, '.baori/ship/1/release.json'), 'utf8'),
    ) as {
      source_build: { digest: string }
    }
    assert.deepEqual(puts(network.log), [
      `/_baori/v1/trusted-roots/${shippedRoot().digest}`,
      `/_baori/v1/sources/${release.source_build.digest}`,
      '/_baori/v1/environments/staging/desired',
    ])
    assert.equal(network.log[0]?.method, 'GET')
    const upload = JSON.parse(String(network.log.at(-1)?.body)) as {
      desired: { payloadType: string; payload: string }
      release_bundle: string
      approval_bundle?: string
    }
    assert.equal(upload.approval_bundle, undefined)
    const bundle = readFileSync(join(scratch.root, '.baori/ship/1/release.sigstore.json'))
    assert.equal(upload.release_bundle, bundle.toString('base64'))
    const key = { keyid: scratch.key.signer.keyid, scheme: scratch.key.signer.scheme }
    const verified = await verifyEnvelope(JSON.stringify(upload.desired), {
      payloadType: 'application/vnd.baori.c9.desired-state.v1+json',
      keys: [{ ...key, publicKeyPem: pem(scratch.key.publicDer) }],
    })
    assert.ok(verified.ok)
    const state = JSON.parse(Buffer.from(verified.bytes).toString('utf8')) as Record<
      string,
      unknown
    >
    assert.equal(state.environment, 'staging')
    assert.equal(state.server, serverId)
    assert.equal(
      state.release_digest,
      digestOf(readFileSync(join(scratch.root, '.baori/ship/1/release.json'))),
    )
    assert.equal(state.contract_version, '1')
    assert.deepEqual(state.trust_policy, { digest: scratch.policy, sequence: 1 })
    assert.ok(
      io.lines.some((line) => line.includes('Release 1 is sent for staging')),
      io.lines.join('\n'),
    )
    assert.ok(network.log.every((one) => one.url.startsWith(origin)))
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
// @obligation AC-25
void test('UE-19: baori release with no connected server posts nothing and prints one line saying so', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    const network = fakeNetwork(accepting())
    const io = keep(scratch.root)
    const outcome = await releaseOver(staging, io, {
      ...commandSeams(scratch),
      fetch: network.fetch,
    })
    assert.equal(outcome.answer, undefined)
    assert.deepEqual(network.log, [])
    const said = io.lines.filter((line) => line.includes('No server is connected'))
    assert.equal(said.length, 1)
    assert.match(said[0] ?? '', /baori policy:send --to/u)
    assert.ok(existsSync(join(scratch.root, '.baori/ship/1/release.json')))
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
// @obligation AC-25
void test('UE-19: baori release refuses, before it sends anything, when the recorded server has no id to name', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch, null)
    const network = fakeNetwork(accepting())
    await assert.rejects(
      releaseOver(staging, keep(scratch.root), { ...commandSeams(scratch), fetch: network.fetch }),
      { code: 'road-no-server-id', message: /baori policy:send --to/u },
    )
    assert.deepEqual(network.log, [])
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
// @obligation AC-25
void test('UE-19: baori release refuses, and does not skip, when the server holds a different policy digest', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const network = fakeNetwork(() => ({
      status: 200,
      body: [],
      headers: { 'baori-policy-digest': otherDigest },
    }))
    await assert.rejects(
      releaseOver(staging, keep(scratch.root), { ...commandSeams(scratch), fetch: network.fetch }),
      { code: 'road-policy-mismatch' },
    )
    assert.deepEqual(puts(network.log), [])
    assert.ok(!existsSync(join(scratch.root, '.baori/ship/1')))
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
// @obligation AC-26
void test('UE-19: a source accepted with the desired state refused is a half-send that names the failed part, and a rerun is accepted', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const refusing = fakeNetwork(
      accepting({
        status: 409,
        body: { code: 'desired-old-sequence', sentence: 'That sequence is old' },
      }),
    )
    await assert.rejects(
      releaseOver(staging, keep(scratch.root), { ...commandSeams(scratch), fetch: refusing.fetch }),
      (error: Error) => {
        assert.equal((error as { code?: string }).code, 'road-half-sent')
        assert.match(
          error.message,
          /The source reached the server but the release did not: That sequence is old\. Nothing runs\./u,
        )
        return true
      },
    )
    const again = fakeNetwork((request) =>
      request.method === 'GET' ? { status: 200, body: [] } : { status: 200 },
    )
    const io = keep(scratch.root)
    const outcome = await releaseOver(staging, io, { ...commandSeams(scratch), fetch: again.fetch })
    assert.equal(outcome.answer?.status, 200)
    assert.equal(puts(again.log).length, 3)
    const timing = fakeNetwork((request) => {
      if (request.url.includes('/desired')) return new DOMException('slow', 'TimeoutError')
      return request.method === 'GET' ? { status: 200, body: [] } : { status: 201 }
    })
    await assert.rejects(
      releaseOver(staging, keep(scratch.root), { ...commandSeams(scratch), fetch: timing.fetch }),
      { code: 'road-half-sent', message: /did not answer in 30 seconds/u },
    )
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
void test('UE-19: the source being refused before anything arrived is the server own refusal, and --env defaults to staging for test and production for strict', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const refusing = fakeNetwork((request) =>
      request.method === 'GET'
        ? { status: 200, body: [] }
        : {
            status: 403,
            body: { code: 'signer-not-trusted', sentence: 'That key is not in the policy.' },
          },
    )
    await assert.rejects(
      releaseOver(staging, keep(scratch.root), { ...commandSeams(scratch), fetch: refusing.fetch }),
      { code: 'road-refused', serverCode: 'signer-not-trusted' },
    )
    assert.equal(releaseFlagsOf([]).environment, 'staging')
    assert.equal(releaseFlagsOf(['--sign', 'strict']).environment, 'production')
    assert.equal(releaseFlagsOf(['--sign', 'strict', '--env', 'qa']).environment, 'qa')
    assert.equal(releaseFlagsOf(['--env', 'qa-2']).environment, 'qa-2')
  } finally {
    scratch.drop()
  }
})

const shippedFile = new URL('../../contract/trust/sigstore-trusted-root.json', import.meta.url)

// @obligation UE-19
void test('UE-19: the desired state names the shipped trusted root, and that root is offered to the server first', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    const shipped = loadTrustedRoot(readFileSync(shippedFile))
    assert.ok(shipped.ok)
    assert.ok(shipped.root.serial >= 1)
    assert.equal(shippedRoot().digest, shipped.root.digest)
    await connect(scratch)
    const network = fakeNetwork(accepting())
    const io = keep(scratch.root)
    await releaseOver(staging, io, { ...commandSeams(scratch), fetch: network.fetch })
    const offered = network.log.find((one) => one.url.includes('/trusted-roots/'))
    assert.ok(offered)
    assert.equal(
      offered.headers['content-type'],
      'application/vnd.dev.sigstore.trustedroot+json;version=0.1',
    )
    assert.deepEqual(new Uint8Array(offered.body as Uint8Array), new Uint8Array(shipped.root.bytes))
    const upload = JSON.parse(String(network.log.at(-1)?.body)) as {
      desired: { payload: string }
    }
    const state = JSON.parse(Buffer.from(upload.desired.payload, 'base64').toString('utf8')) as {
      trusted_root_ref: unknown
    }
    assert.deepEqual(state.trusted_root_ref, {
      serial: shipped.root.serial,
      expires_at: shipped.root.expires_at,
      digest: digestOf(readFileSync(shippedFile)),
    })
    assert.ok(io.lines.some((line) => line.includes('The server now holds trusted root 1.')))
  } finally {
    scratch.drop()
  }
})

// @obligation UE-19
void test('UE-19: a server holding the same or a newer root keeps it and the send goes on; any other root refusal stops it', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const rootAnswer =
      (reply: Reply) =>
      (request: Logged): Reply => {
        if (request.method === 'GET') return { status: 200, body: [] }
        return request.url.includes('/trusted-roots/') ? reply : { status: 201 }
      }
    const newer = fakeNetwork(
      rootAnswer({ status: 409, body: { code: 'root-lower-serial', sentence: 'Not newer.' } }),
    )
    const sent = await releaseOver(staging, keep(scratch.root), {
      ...commandSeams(scratch),
      fetch: newer.fetch,
    })
    assert.equal(sent.answer?.status, 201)
    assert.equal(puts(newer.log).length, 3)
    const same = fakeNetwork(rootAnswer({ status: 200 }))
    const io = keep(scratch.root)
    await releaseOver(staging, io, { ...commandSeams(scratch), fetch: same.fetch })
    assert.ok(!io.lines.some((line) => line.includes('now holds trusted root')))
    const unchained = fakeNetwork(
      rootAnswer({ status: 409, body: { code: 'root-not-chained', sentence: 'Not chained.' } }),
    )
    await assert.rejects(
      releaseOver(staging, keep(scratch.root), {
        ...commandSeams(scratch),
        fetch: unchained.fetch,
      }),
      { code: 'road-refused', serverCode: 'root-not-chained' },
    )
    assert.equal(puts(unchained.log).length, 1, 'nothing after a refused root')
    assert.throws(() => shippedRoot(() => 'file:///nowhere/sigstore-trusted-root.json'), {
      code: 'release-input-broken',
    })
  } finally {
    scratch.drop()
  }
})

// @obligation AC-27
void test('AC-27: baori release to production with a test key is refused before anything is built, signed or sent', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await connect(scratch)
    const network = fakeNetwork(accepting())
    for (const env of ['production', 'prod', 'live']) {
      const flags = releaseFlagsOf(['--sign', 'test', '--env', env])
      await assert.rejects(
        releaseOver(flags, keep(scratch.root), { ...commandSeams(scratch), fetch: network.fetch }),
        (error: unknown) => (error as { code?: string }).code === 'signer-strict-test-key',
      )
    }
    assert.deepEqual(network.log, [])
    assert.equal(existsSync(join(scratch.root, '.baori/ship/1')), false)
  } finally {
    scratch.drop()
  }
})
