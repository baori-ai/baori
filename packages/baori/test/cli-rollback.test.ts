import assert from 'node:assert/strict'
import { test } from 'node:test'

import { envelopeOfBundle, verifyEnvelope, type Signer } from '@baori/contract/signing'

import { rollbackCommand } from '../src/cli/rollback/rollback-command.js'
import { rollbackFlagsOf } from '../src/cli/rollback/rollback-flags.js'
import { writeServerRecord } from '../src/road/record.js'
import type { SignerScope } from '../src/seams/signer.js'
import { keep } from './cli-support.js'
import { commandSeams, scratchProject, type Scratch } from './release/release-projects.js'
import { fixedClock, testKey } from './release/release-support.js'
import {
  fakeNetwork,
  origin,
  otherDigest,
  policyDigest,
  type Logged,
  type Reply,
} from './road/road-support.js'

const newer = `sha256:${'11'.repeat(32)}`
const older = `sha256:${'22'.repeat(32)}`
const oldest = `sha256:${'33'.repeat(32)}`
const approved = [
  { digest: newer, approved_at: '2026-11-25T10:00:00Z', serving: true },
  { digest: older, approved_at: '2026-11-24T10:00:00Z', serving: false },
  { digest: oldest, approved_at: '2026-11-23T10:00:00Z', serving: false },
]

const pem = (der: string): string =>
  `-----BEGIN PUBLIC KEY-----\n${(der.match(/.{1,64}/gu) ?? []).join('\n')}\n-----END PUBLIC KEY-----\n`

const serving = (request: Logged): Reply =>
  request.method === 'GET'
    ? { status: 200, body: { releases: approved } }
    : { status: 201, body: {} }

/** What the signer was asked for, kept by the test. */
class Calls {
  scope: SignerScope = 'test'
  signed = 0
  readonly order: string[] = []
  count(): void {
    this.signed += 1
  }
  asked(scope: SignerScope, lines: number): void {
    this.scope = scope
    this.order.push(`prompt after ${String(lines)} lines`)
  }
}

interface Setup {
  readonly scratch: Scratch
  readonly calls: Calls
}

async function setup(connected = true): Promise<Setup> {
  const scratch = scratchProject(testKey('ec'))
  if (connected)
    await writeServerRecord(scratch.root, {
      origin,
      policyDigest,
      recordedAt: '2026-11-26T09:00:00.000Z',
    })
  return { scratch, calls: new Calls() }
}

interface Given {
  readonly answer?: (request: Logged) => Reply | Error
  readonly signerOf?: (scope: SignerScope) => Promise<Signer>
}

function seamsOf({ scratch, calls }: Setup, io: { lines: string[] }, given: Given = {}) {
  const answer = given.answer ?? serving
  const { signerOf } = given
  const network = fakeNetwork(answer)
  const base = commandSeams(scratch)
  const seams = {
    buildGuard: base.buildGuard,
    fetch: network.fetch,
    release: {
      ...base.release,
      clock: fixedClock,
      signer: async (scope: SignerScope) => {
        calls.asked(scope, io.lines.length)
        const given = (await signerOf?.(scope)) ?? scratch.key.signer
        return {
          keyid: given.keyid,
          scheme: given.scheme,
          presence: true,
          sign: (bytes: Uint8Array) => {
            calls.count()
            return given.sign(bytes)
          },
        }
      },
    },
  }
  return { network, seams }
}

// @obligation UE-18
// @obligation AC-23
void test('UE-18: baori rollback names the target and date, opens one strict presence prompt, sends one signed request and prints the release now running', async () => {
  const setup_ = await setup()
  try {
    const io = keep(setup_.scratch.root)
    const { network, seams } = seamsOf(setup_, io)
    assert.equal(await rollbackCommand([], io, seams), 0)
    const said = io.lines.join('\n')
    assert.match(
      said,
      new RegExp(`roll production back to release ${older}, approved on 2026-11-24`, 'u'),
    )
    assert.match(said, new RegExp(`production now runs release ${older}\\.`, 'u'))
    assert.equal(setup_.calls.scope, 'strict')
    assert.deepEqual(setup_.calls.order, ['prompt after 1 lines'])
    assert.equal(setup_.calls.signed, 1)
    const sent = network.log.filter((one) => one.method === 'PUT')
    assert.equal(sent.length, 1)
    const [put] = sent
    assert.ok(put)
    assert.equal(put.url, `${origin}/_baori/v1/environments/production/rollback`)
    assert.ok(network.log.every((one) => one.url.startsWith(origin)))
    assert.ok(network.log.every((one) => !/eliyce|egret/iu.test(one.url)))
    const envelope = envelopeOfBundle(Buffer.from(put.body as Uint8Array))
    const key = setup_.scratch.key
    const verified = await verifyEnvelope(JSON.stringify(envelope), {
      payloadType: 'application/vnd.baori.rollback-request.v1+json',
      keys: [
        { keyid: key.signer.keyid, scheme: key.signer.scheme, publicKeyPem: pem(key.publicDer) },
      ],
    })
    assert.ok(verified.ok)
    assert.deepEqual(JSON.parse(Buffer.from(verified.bytes).toString('utf8')), {
      environment: 'production',
      target_release_digest: older,
      serving_release_digest: newer,
      sequence: fixedClock().getTime(),
      issued_at: '2026-11-26T10:00:00Z',
      expires_at: '2026-11-26T10:05:00Z',
      policy_digest: policyDigest,
      contract_version: '1',
    })
  } finally {
    setup_.scratch.drop()
  }
})

// @obligation UE-18
// @obligation AC-24
void test('UE-18: with no earlier approved release, baori rollback prints one sentence, opens no prompt and posts nothing', async () => {
  const setup_ = await setup()
  try {
    const only = (request: Logged): Reply =>
      request.method === 'GET'
        ? { status: 200, body: { releases: [approved[0]] } }
        : { status: 201 }
    const io = keep(setup_.scratch.root)
    const { network, seams } = seamsOf(setup_, io, { answer: only })
    await assert.rejects(rollbackCommand(['--env', 'qa'], io, seams), {
      code: 'road-no-earlier-release',
      message: 'There is no earlier approved release to go back to.',
    })
    assert.equal(setup_.calls.order.length, 0)
    assert.deepEqual(
      network.log.filter((one) => one.method === 'PUT'),
      [],
    )
  } finally {
    setup_.scratch.drop()
  }
})

// @obligation UE-18
void test('UE-18: the default target is the newest approved release older than the one serving, never forward', async () => {
  const setup_ = await setup()
  try {
    const afterOne = [
      { ...approved[0], serving: false },
      { ...approved[1], serving: true },
      approved[2],
    ]
    const listing =
      (releases: readonly unknown[]) =>
      (request: Logged): Reply =>
        request.method === 'GET' ? { status: 200, body: { releases } } : { status: 201 }
    const io = keep(setup_.scratch.root)
    const { seams } = seamsOf(setup_, io, { answer: listing(afterOne) })
    await rollbackCommand(['--env', 'qa'], io, seams)
    assert.ok(
      io.lines.some((line) => line.includes(`back to release ${oldest}`)),
      io.lines.join('\n'),
    )
    assert.ok(!io.lines.some((line) => line.includes(newer)))
    const none = keep(setup_.scratch.root)
    const quiet = seamsOf(setup_, none, {
      answer: listing(approved.map((one) => ({ ...one, serving: false }))),
    })
    await assert.rejects(rollbackCommand(['--env', 'qa'], none, quiet.seams), {
      code: 'road-no-earlier-release',
    })
    assert.deepEqual(
      quiet.network.log.filter((one) => one.method === 'PUT'),
      [],
    )
  } finally {
    setup_.scratch.drop()
  }
})

// @obligation UE-18
// @obligation AC-24
void test('UE-18: a cancelled prompt, a refused test key and no connected server send nothing', async () => {
  const setup_ = await setup()
  try {
    const io = keep(setup_.scratch.root)
    const cancelled = seamsOf(setup_, io, {
      signerOf: () =>
        Promise.resolve({
          ...setup_.scratch.key.signer,
          sign: () => Promise.reject(new Error('The prompt was cancelled.')),
        }),
    })
    await assert.rejects(rollbackCommand([], io, cancelled.seams), /prompt was cancelled/u)
    const testKeyRefused = seamsOf(setup_, io, {
      signerOf: () =>
        Promise.reject(new Error('A strict signature never comes from the test key.')),
    })
    await assert.rejects(rollbackCommand([], io, testKeyRefused.seams), /test key/u)
    for (const one of [cancelled, testKeyRefused])
      assert.deepEqual(
        one.network.log.filter((request) => request.method === 'PUT'),
        [],
      )
  } finally {
    setup_.scratch.drop()
  }
  const none = await setup(false)
  try {
    const io = keep(none.scratch.root)
    const { network, seams } = seamsOf(none, io)
    await assert.rejects(rollbackCommand([], io, seams), { code: 'road-no-server' })
    assert.deepEqual(network.log, [])
  } finally {
    none.scratch.drop()
  }
})

// @obligation UE-18
void test('UE-18: naming the target makes a repeat idempotent: the serving release answers already running, and an unlisted one is refused', async () => {
  const setup_ = await setup()
  try {
    const io = keep(setup_.scratch.root)
    const again = (request: Logged): Reply =>
      request.method === 'GET' ? { status: 200, body: { releases: approved } } : { status: 200 }
    const { network, seams } = seamsOf(setup_, io, { answer: again })
    await rollbackCommand(['--to', newer], io, seams)
    assert.match(
      io.lines.at(-1) ?? '',
      new RegExp(`production already runs release ${newer}\\. Nothing changed\\.`, 'u'),
    )
    assert.equal(network.log.filter((one) => one.method === 'PUT').length, 1)
    await assert.rejects(rollbackCommand(['--to', otherDigest], io, seams), {
      code: 'road-refused',
      message: /does not list that release/u,
    })
    assert.equal(network.log.filter((one) => one.method === 'PUT').length, 1)
    const refusing = seamsOf(setup_, io, {
      answer: (request) =>
        request.method === 'GET'
          ? { status: 200, body: { releases: approved } }
          : {
              status: 403,
              body: { code: 'rollback-not-person', sentence: 'Only a person can roll back' },
            },
    })
    await assert.rejects(rollbackCommand([], io, refusing.seams), {
      code: 'road-refused',
      serverCode: 'rollback-not-person',
    })
  } finally {
    setup_.scratch.drop()
  }
})

// @obligation UE-18
void test('UE-18: the flags of baori rollback are the environment and the release, and nothing else', () => {
  assert.deepEqual(rollbackFlagsOf([]), { environment: 'production' })
  assert.deepEqual(rollbackFlagsOf(['--env', 'qa', '--to', older]), {
    environment: 'qa',
    to: older,
  })
  assert.throws(() => rollbackFlagsOf(['--env', 'Prod']), /--env takes a lowercase name/u)
  assert.throws(() => rollbackFlagsOf(['--to', 'latest']), /--to takes a release digest/u)
  assert.throws(() => rollbackFlagsOf(['--yes']), /Unknown option '--yes'/u)
})
