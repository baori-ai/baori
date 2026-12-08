import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Signer } from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { releaseFlagsOf } from '../src/cli/release/release-flags.js'
import { ciReleasingOf, withoutPrompt } from '../src/release/ci/release-ci.js'
import { realNet, sigstoreCall } from '../src/release/keyless/net.js'
import { rekorEntry } from '../src/release/keyless/rekor.js'
import { roadClientFor } from '../src/road/client.js'
import { writeServerRecord } from '../src/road/record.js'
import { shippedRoot } from '../src/road/trusted-root.js'
import { keep } from './cli-support.js'
import {
  commandSeams,
  scratchProject,
  shopProject,
  type Scratch,
} from './release/release-projects.js'
import { testKey, withReleaseLocks } from './release/release-support.js'
import { fakeNetwork, origin, type Logged } from './road/road-support.js'

type Behaviour = 'timeout' | 'refused' | number

const jwt = (claims: object): string =>
  ['{}', JSON.stringify(claims), 'sig']
    .map((one) => Buffer.from(one).toString('base64url'))
    .join('.')
const githubEnv: Record<string, string> = {
  GITHUB_ACTIONS: 'true',
  ACTIONS_ID_TOKEN_REQUEST_URL: 'https://token.actions.fake.test/token?api-version=2.0',
  ACTIONS_ID_TOKEN_REQUEST_TOKEN: 'request-token',
}

/** A Sigstore that is down or refusing: each Fulcio call takes the next behaviour; the token endpoint answers. */
function downSigstore(fulcio: Behaviour[]) {
  const calls: string[] = []
  const fetcher = (input: string | URL | Request): Promise<Response> => {
    const url = new URL(input as string)
    calls.push(url.host)
    if (url.host === 'token.actions.fake.test') {
      const value = jwt({ sub: 'repo:acme/refund-helper', aud: 'sigstore' })
      return Promise.resolve(Response.json({ value }))
    }
    const behaviour = fulcio.shift() ?? 'refused'
    if (behaviour === 'timeout')
      return Promise.reject(Object.assign(new Error('late'), { name: 'TimeoutError' }))
    if (behaviour === 'refused') return Promise.reject(new TypeError('fetch failed'))
    return Promise.resolve(Response.json({ message: 'no' }, { status: behaviour }))
  }
  return { calls, fetch: fetcher }
}

interface Run {
  readonly flags?: string[]
  readonly env?: Record<string, string>
  readonly fulcio?: Behaviour[]
  readonly signer?: () => Promise<Signer>
  readonly clock?: () => number
  readonly connected?: boolean
}

/** A connected server that approves nothing yet and accepts every put; its log is what reached it. */
async function connectedRoad(scratch: Scratch, run: Run) {
  const network = fakeNetwork((request) =>
    request.method === 'GET' ? { status: 200, body: [] } : { status: 201 },
  )
  if (run.connected !== true) return { log: network.log, seams: {} }
  await writeServerRecord(scratch.root, {
    origin,
    policyDigest: scratch.policy,
    recordedAt: '2026-11-26T09:00:00.000Z',
    server: '5e'.repeat(32),
  })
  const road = (server: Parameters<typeof roadClientFor>[0]) => roadClientFor(server, network.fetch)
  return { log: network.log, seams: { road } }
}

const puts = (log: readonly Logged[]): number => log.filter((one) => one.method === 'PUT').length

/** Runs baori release --ci with a down Sigstore; gives the exit code, the one line and what was reached. */
async function ciRun(scratch: Scratch, run: Run = {}) {
  const fake = downSigstore(run.fulcio ?? [])
  const pauses: number[] = []
  const signed: string[] = []
  const seams = commandSeams(scratch)
  const io = keep(scratch.root)
  const server = await connectedRoad(scratch, run)
  const net = {
    fetch: fake.fetch,
    now: run.clock ?? (() => 0),
    sleep: (ms: number) => Promise.resolve(void pauses.push(ms)),
  }
  const signer = (): Promise<Signer> => {
    signed.push('signer')
    return run.signer?.() ?? Promise.resolve(scratch.key.signer)
  }
  const code = await releaseCommand(releaseFlagsOf(['--ci', ...(run.flags ?? [])]), io, {
    ...seams,
    release: { ...seams.release, signer },
    env: withReleaseLocks((name) => (run.env ?? githubEnv)[name]),
    fetch: fake.fetch,
    keyless: { net },
    ...server.seams,
  })
  assert.equal(io.lines.length, 1)
  const line = JSON.parse(io.lines[0] ?? '') as Record<string, unknown>
  return { code, line, calls: fake.calls, pauses, signed, road: server.log }
}

const written = (scratch: Scratch): boolean => existsSync(join(scratch.root, '.baori/ship/1'))

// @obligation AC-34
void test('EF-19 AC-34: --ci to production is refused with release-ci-production before any signing, key or not, Sigstore down', async () => {
  const scratch = scratchProject()
  try {
    const noKey = () => Promise.reject(new Error('no stored key'))
    for (const run of [
      { flags: ['--env', 'production'] },
      { flags: ['--sign', 'strict'] },
      { flags: ['--env', 'production'], signer: noKey },
    ]) {
      const { code, line, calls, signed } = await ciRun(scratch, run)
      assert.equal(code, 1)
      assert.equal(line.code, 'release-ci-production')
      assert.deepEqual([calls, signed], [[], []])
      assert.equal(written(scratch), false)
    }
  } finally {
    scratch.drop()
  }
})

// @obligation AC-34
void test('EF-19 AC-34: no prompt ever appears without a TTY: strict or a presence signer is refused with release-ci-prompt', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    assert.notEqual(process.stdin.isTTY, true)
    const strict = await ciRun(scratch, { flags: ['--sign', 'strict', '--env', 'qa'] })
    assert.equal(strict.line.code, 'release-ci-prompt')
    assert.deepEqual(strict.signed, [])
    const presence = { ...scratch.key.signer, presence: true }
    const asked = await ciRun(scratch, { env: {}, signer: () => Promise.resolve(presence) })
    assert.equal(asked.code, 1)
    assert.equal(asked.line.code, 'release-ci-prompt')
    const choice = withoutPrompt(() => Promise.resolve(scratch.key.signer))
    await assert.rejects(choice('strict', { root: scratch.root, id: 'P-1' }), /every answer/u)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-32
void test('EF-19 AC-32: Fulcio unreachable or 5xx after 2 retries within 30 s signs test with the stored key and says why', async () => {
  const cases: [Behaviour[], string][] = [
    [['refused', 'refused', 'refused'], 'Fulcio could not be reached'],
    [[503, 502, 500], 'Fulcio answered 500'],
    [['timeout', 503, 'timeout'], 'Fulcio timed out'],
  ]
  for (const [fulcio, reason] of cases) {
    const scratch = shopProject(testKey('ec'))
    try {
      const { code, line, calls, pauses } = await ciRun(scratch, { fulcio })
      assert.equal(code, 0, reason)
      const keyid = scratch.key.signer.keyid
      assert.deepEqual(
        [line.signer, line.keyid, line.reason, line.fallback],
        ['test-key', keyid, reason, 'test-key'],
      )
      assert.deepEqual(pauses, [1000, 2000])
      assert.equal(calls.filter((host) => host === 'fulcio.sigstore.dev').length, 3)
      assert.equal(written(scratch), true)
    } finally {
      scratch.drop()
    }
  }
})

// @obligation AC-32
void test('EF-19 AC-32: a Fulcio 4xx fails without fallback, and the retries stop at the 30 second budget', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    const refused = await ciRun(scratch, { fulcio: [400] })
    assert.equal(refused.code, 1)
    assert.equal(refused.line.code, 'release-sign-failed')
    assert.match(String(refused.line.message), /Fulcio refused the certificate with 400: no/u)
    assert.equal(written(scratch), false)
    let now = 0
    const late = await ciRun(scratch, { clock: () => (now += 20_000) })
    assert.equal(late.line.fallback, 'test-key')
    assert.equal(late.calls.filter((host) => host === 'fulcio.sigstore.dev').length, 1)
    assert.deepEqual(late.pauses, [])
  } finally {
    scratch.drop()
  }
})

void test('EF-19: with no CI token the stored test key signs and says so; a CI with no keyless pin is refused', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    const plain = await ciRun(scratch, { env: {} })
    assert.equal(plain.code, 0)
    assert.equal(plain.line.signer, 'test-key')
    assert.equal(plain.line.fallback, undefined)
    assert.match(String(plain.line.reason), /no OIDC token/u)
    const gitlab = { GITLAB_CI: 'true', SIGSTORE_ID_TOKEN: jwt({ sub: 'p', aud: 'sigstore' }) }
    const unpinned = await ciRun(scratch, { env: gitlab })
    assert.equal(unpinned.line.code, 'release-sign-failed')
    assert.match(String(unpinned.line.message), /no keyless gitlab identity/u)
  } finally {
    scratch.drop()
  }
})

const line = (fetcher: typeof fetch) => ({
  net: { fetch: fetcher, now: () => 0, sleep: () => Promise.resolve() },
  budget: { deadline: 30_000 },
  base: 'https://rekor.fake.test',
})
const reply = (status: number, location?: string) => (): Promise<Response> =>
  Promise.resolve(
    new Response('{}', { status, headers: location === undefined ? {} : { location } }),
  )

const logged = (body: object) => (): Promise<Response> =>
  Promise.resolve(Response.json({ uuid: body }, { status: 201 }))
const head = { verification: { signedEntryTimestamp: 'c2V0' } }
const entry = {
  body: Buffer.from('{"kind":"dsse","apiVersion":"0.0.1"}').toString('base64'),
  logID: 'ab',
  logIndex: 1,
  integratedTime: 1,
}
const proof = { signedEntryTimestamp: 'c2V0' }

void test('EF-19: Rekor refusals: a 4xx, a 409 with no place or another host, an unreadable existing entry', async () => {
  const cases: [typeof fetch, RegExp][] = [
    [reply(400), /Rekor refused the entry with 400/u],
    [reply(409), /names no place on its own host/u],
    [reply(409, 'https://elsewhere.test/api/v1/log/entries/1'), /on its own host/u],
    [reply(200), /no single entry/u],
    [logged({ verification: {} }), /no signed entry timestamp/u],
    [logged({ verification: { signedEntryTimestamp: 'c2V0' } }), /no readable body/u],
    [logged({ body: 'e30=', ...head }), /no readable log id/u],
    [logged({ body: 'e30=', ...head, logID: 'ab', logIndex: 1, integratedTime: 1 }), /no kind/u],
    [logged({ ...entry, verification: { signedEntryTimestamp: 'c2V0' } }), /no inclusion proof/u],
    [logged({ ...entry, verification: { ...proof, inclusionProof: {} } }), /no signed checkpoint/u],
    [
      logged({ ...entry, verification: { ...proof, inclusionProof: { checkpoint: 'c' } } }),
      /no readable inclusion/u,
    ],
    [
      logged({
        ...entry,
        verification: {
          ...proof,
          inclusionProof: {
            checkpoint: 'c',
            logIndex: 0,
            rootHash: 'ab',
            treeSize: 1,
            hashes: ['zz'],
          },
        },
      }),
      /no readable inclusion/u,
    ],
  ]
  for (const [fetcher, says] of cases)
    await assert.rejects(rekorEntry(line(fetcher), '{}', 'pem'), says)
  let calls = 0
  const gone = (): Promise<Response> =>
    reply((calls += 1) === 1 ? 409 : 404, '/api/v1/log/entries/1')()
  await assert.rejects(rekorEntry(line(gone), '{}', 'pem'), /answered 404 for the existing entry/u)
  const spent = { ...line(reply(500)), budget: { deadline: -1 } }
  await assert.rejects(
    sigstoreCall(spent, 'Rekor', { url: 'https://rekor.fake.test', init: {} }),
    /Rekor was not reached within 30 seconds/u,
  )
})

void test('EF-19: the real net and the default CI seams read the wall clock, a timer, the process env and global fetch', async () => {
  const net = realNet()
  assert.equal(typeof net.now(), 'number')
  await net.sleep(0)
  process.env.BAORI_WH_PROBE = 'seen'
  const ci = ciReleasingOf({}, shippedRoot)
  assert.equal(ci.env('BAORI_WH_PROBE'), 'seen')
  assert.equal(ci.fetch, fetch)
  delete process.env.BAORI_WH_PROBE
})

// @obligation AC-22
void test('AC-22: --ci to a connected server with no keyless identity stops with ci_identity_missing, no prompt, no test key', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    assert.notEqual(process.stdin.isTTY, true)
    const gitlab = { GITLAB_CI: 'true', SIGSTORE_ID_TOKEN: jwt({ sub: 'p', aud: 'sigstore' }) }
    for (const env of [{}, gitlab]) {
      const { code, line, signed, road } = await ciRun(scratch, { env, connected: true })
      assert.equal(code, 1)
      assert.equal(line.code, 'ci_identity_missing')
      assert.match(String(line.next_step), /OIDC token for Sigstore/u)
      assert.match(String(line.message), /never the stored test key/u)
      assert.deepEqual(signed, [])
      assert.equal(puts(road), 0)
      assert.equal(written(scratch), false)
    }
  } finally {
    scratch.drop()
  }
})

// @obligation AC-21
void test('AC-21: a Sigstore outage on --ci to a connected server never falls back to the stored test key', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    const fulcio: Behaviour[] = ['refused', 'refused', 'refused']
    const { code, line, signed, road } = await ciRun(scratch, { fulcio, connected: true })
    assert.deepEqual([code, line.code], [1, 'release-sign-failed'])
    assert.match(String(line.message), /never falls back to the stored test key/u)
    assert.deepEqual(signed, [])
    assert.equal(puts(road), 0)
  } finally {
    scratch.drop()
  }
})
