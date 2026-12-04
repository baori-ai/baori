import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { roadClientFor, type SourceSending } from '../src/road/client.js'
import { readServerRecord, writeServerRecord } from '../src/road/record.js'
import { serverRecordPath } from '../src/seams/road.js'
import {
  fakeNetwork,
  origin,
  otherDigest,
  policyDigest,
  serverOf,
  type Logged,
} from './road/road-support.js'

const at = (log: readonly Logged[], index: number): Logged => {
  const one = log[index]
  assert.ok(one)
  return one
}

const code =
  (want: string) =>
  (error: unknown): boolean => {
    assert.equal((error as { code?: string }).code, want)
    return true
  }

// @obligation UE-19
void test('UE-19: the road client puts the source, the desired state, people and rollback on the recorded origin only', async () => {
  const { fetch, log } = fakeNetwork(() => ({ status: 201 }))
  const client: SourceSending = roadClientFor(serverOf(), fetch)
  const digest = `sha256:${'cc'.repeat(32)}`
  const source = await client.putSource(digest, new Uint8Array([1, 2]), new Uint8Array([123]))
  assert.deepEqual(source, { status: 201, sentence: 'The server stored it.' })
  const desired = new TextEncoder().encode('{"payloadType":"x"}')
  await client.putDesired('staging', {
    desired,
    releaseBundle: new Uint8Array([1]),
    approvalBundle: new Uint8Array([2]),
  })
  await client.putPeople(digest, new Uint8Array([3]))
  await client.putRollback('production', new Uint8Array([4]))
  await client.putTrustedRoot(digest, new Uint8Array([5]))
  assert.deepEqual(
    log.map((one) => `${one.method} ${one.url}`),
    [
      `PUT ${origin}/_baori/v1/sources/${digest}`,
      `PUT ${origin}/_baori/v1/environments/staging/desired`,
      `PUT ${origin}/_baori/v1/people/${digest}`,
      `PUT ${origin}/_baori/v1/environments/production/rollback`,
      `PUT ${origin}/_baori/v1/trusted-roots/${digest}`,
    ],
  )
  assert.equal(at(log, 0).headers['baori-release-bundle'], 'ew')
  assert.equal(at(log, 0).headers['content-type'], 'application/zstd')
  assert.equal(at(log, 1).headers['content-type'], 'application/vnd.baori.desired-upload.v1+json')
  assert.deepEqual(JSON.parse(String(at(log, 1).body)), {
    desired: { payloadType: 'x' },
    release_bundle: 'AQ==',
    approval_bundle: 'Ag==',
  })
  assert.equal(at(log, 3).headers['content-type'], 'application/vnd.dev.sigstore.bundle.v0.3+json')
  for (const one of log) {
    assert.equal(one.redirect, 'error')
    assert.equal(one.hasTimeout, true)
    assert.doesNotMatch(one.url, /eliyce|egret|baori\.ai/iu)
  }
})

// @obligation UE-19
void test('UE-19: the approved releases and the fix-it count are read from the server, and a refusal keeps its code and sentence', async () => {
  const { fetch } = fakeNetwork((request) => {
    if (request.url.endsWith('/approved'))
      return {
        status: 200,
        body: {
          releases: [
            { digest: otherDigest, approved_at: '2026-11-25T10:00:00Z', serving: true },
            { release_digest: policyDigest, approved_at: '2026-11-24T10:00:00Z' },
            { digest: 7 },
          ],
        },
      }
    if (request.url.endsWith('/fix-it'))
      return { status: 200, body: { failed_tries: 3, waiting_on_person: false } }
    return { status: 409, body: { code: 'desired-old-sequence', sentence: 'That is older.' } }
  })
  const client = roadClientFor(serverOf(), fetch)
  assert.deepEqual(await client.approvedReleases('production'), [
    { releaseDigest: otherDigest, approvedAt: '2026-11-25T10:00:00Z', serving: true },
    { releaseDigest: policyDigest, approvedAt: '2026-11-24T10:00:00Z', serving: false },
  ])
  assert.deepEqual(await client.fixIt('production'), { failedTries: 3, waitingOnPerson: false })
  const refused = await client.putRollback('production', new Uint8Array())
  assert.deepEqual(refused, {
    status: 409,
    code: 'desired-old-sequence',
    sentence: 'That is older.',
  })
})

// @obligation UE-19
void test('UE-19: the road client refuses an http or Eliyce address, a redirect, a timeout and another policy digest', async () => {
  const plain = fakeNetwork(() => ({ status: 200 })).fetch
  assert.throws(
    () => roadClientFor({ ...serverOf(), origin: 'http://runtime.example.test' }, plain),
    {
      code: 'policy-send-insecure',
    },
  )
  assert.throws(
    () => roadClientFor({ ...serverOf(), origin: 'https://app.eliyce-cloud.com' }, plain),
    {
      message: /own runtime/u,
    },
  )
  assert.equal(
    typeof roadClientFor({ ...serverOf(), origin: 'http://127.0.0.1:8080' }, plain),
    'object',
  )
  const failing = (error: Error): ReturnType<typeof roadClientFor> =>
    roadClientFor(serverOf(), fakeNetwork(() => error).fetch)
  const timeout = new DOMException('timed out', 'TimeoutError')
  await assert.rejects(failing(timeout).approvedReleases('staging'), code('road-timeout'))
  const redirect = Object.assign(new TypeError('fetch failed'), {
    cause: new Error('unexpected redirect'),
  })
  await assert.rejects(failing(redirect).approvedReleases('staging'), code('road-redirect'))
  await assert.rejects(failing(new TypeError('fetch failed')).approvedReleases('staging'), {
    code: 'road-refused',
    message: /Nothing answered at https:\/\/runtime\.example\.test/u,
  })
  const moved = fakeNetwork(() => ({
    status: 302,
    headers: { location: 'https://elsewhere.test' },
  }))
  await assert.rejects(
    roadClientFor(serverOf(), moved.fetch).fixIt('staging'),
    code('road-redirect'),
  )
  const other = fakeNetwork(() => ({
    status: 200,
    body: [],
    headers: { 'baori-policy-digest': otherDigest },
  }))
  await assert.rejects(
    roadClientFor(serverOf(), other.fetch).approvedReleases('staging'),
    code('road-policy-mismatch'),
  )
  const same = fakeNetwork(() => ({
    status: 200,
    body: [],
    headers: { 'baori-policy-digest': policyDigest },
  }))
  assert.deepEqual(await roadClientFor(serverOf(), same.fetch).approvedReleases('staging'), [])
  const unwell = fakeNetwork(() => ({ status: 500 }))
  await assert.rejects(
    roadClientFor(serverOf(), unwell.fetch).approvedReleases('staging'),
    code('road-refused'),
  )
  await assert.rejects(
    roadClientFor(serverOf(), unwell.fetch).fixIt('staging'),
    code('road-refused'),
  )
})

// @obligation AC-603
void test('AC-603: the road client reads waiting_on_person beside failed_tries from the fix-it route', async () => {
  const waiting = fakeNetwork(() => ({
    status: 200,
    body: { failed_tries: 2, waiting_on_person: true },
  }))
  assert.deepEqual(await roadClientFor(serverOf(), waiting.fetch).fixIt('staging'), {
    failedTries: 2,
    waitingOnPerson: true,
  })
  assert.equal(
    waiting.log[0]?.url,
    'https://runtime.example.test/_baori/v1/environments/staging/fix-it',
  )
})

// @obligation AC-601
void test('AC-601: a 429, a 500 or a fix-it answer missing a field is refused, never read as a count of 0', async () => {
  const replies = [
    { status: 429, body: { code: 'rate-limited', sentence: 'Slow down.' } },
    { status: 500 },
    { status: 200, body: { failed_tries: 0 } },
    { status: 200, body: { waiting_on_person: false } },
    { status: 200, body: { failed_tries: -1, waiting_on_person: false } },
    { status: 200, body: { failed_tries: 1.5, waiting_on_person: false } },
    { status: 200, body: { failed_tries: 1, waiting_on_person: 'no' } },
    { status: 200, body: null },
  ]
  for (const reply of replies)
    await assert.rejects(
      roadClientFor(serverOf(), fakeNetwork(() => reply).fetch).fixIt('staging'),
      code('road-refused'),
      JSON.stringify(reply),
    )
})

// @obligation UE-19
void test('UE-19: the connected server is recorded 0600 under .baori/local and read back, and a broken record reads as none', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-record-'))
  try {
    assert.equal(await readServerRecord(root), undefined)
    await writeServerRecord(root, serverOf())
    assert.equal(statSync(join(root, serverRecordPath)).mode & 0o777, 0o600)
    assert.deepEqual(await readServerRecord(root), serverOf())
    await writeServerRecord(root, { ...serverOf(), policyDigest: 'not a digest' })
    assert.equal(await readServerRecord(root), undefined)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation EF-03
void test('EF-03: the road client puts the pull, reads the run log with a signed body and marks pulled releases', async () => {
  const { fetch, log } = fakeNetwork((request) => {
    if (request.url.endsWith('/run-log'))
      return {
        status: 200,
        body: { environment: 'test', runs: [], contract_version: '1' },
      }
    if (request.url.endsWith('/approved'))
      return {
        status: 200,
        body: {
          releases: [
            {
              release_digest: otherDigest,
              approved_at: '2026-11-25T10:00:00Z',
              pulled_at: '2026-11-26T10:00:00Z',
              pull_request_digest: policyDigest,
            },
            { release_digest: policyDigest, approved_at: '2026-11-24T10:00:00Z' },
          ],
        },
      }
    return { status: 201 }
  })
  const client = roadClientFor(serverOf(), fetch)
  assert.deepEqual(await client.putPull(otherDigest, new Uint8Array([9])), {
    status: 201,
    sentence: 'The server stored it.',
  })
  const reply = await client.readRunLog('test', new Uint8Array([8]))
  assert.deepEqual(reply, { environment: 'test', runs: [], contract_version: '1' })
  const listed = await client.approvedReleases('test')
  assert.deepEqual(
    listed.map((one) => [one.pulledAt, one.pullRequestDigest]),
    [
      ['2026-11-26T10:00:00Z', policyDigest],
      [undefined, undefined],
    ],
  )
  assert.equal(at(log, 0).method, 'PUT')
  assert.equal(at(log, 0).url, `${origin}/_baori/v1/releases/${otherDigest}/pull`)
  assert.equal(at(log, 1).method, 'POST')
  assert.equal(at(log, 1).url, `${origin}/_baori/v1/environments/test/run-log`)
  assert.equal(at(log, 1).headers['content-type'], 'application/vnd.dev.sigstore.bundle.v0.3+json')
})

// @obligation EF-03
void test('EF-03: a refused pull keeps its server code, and an unreadable or refused run log read is a plain refusal', async () => {
  const refused = fakeNetwork(() => ({
    status: 409,
    body: { code: 'pull-serving-release', sentence: 'This release is serving now.' },
  }))
  const client = roadClientFor(serverOf(), refused.fetch)
  assert.deepEqual(await client.putPull(otherDigest, new Uint8Array()), {
    status: 409,
    code: 'pull-serving-release',
    sentence: 'This release is serving now.',
  })
  await assert.rejects(client.readRunLog('test', new Uint8Array()), {
    code: 'road-refused',
    serverCode: 'pull-serving-release',
  })
  const odd = fakeNetwork(() => ({ status: 200, body: { nothing: true } }))
  await assert.rejects(
    roadClientFor(serverOf(), odd.fetch).readRunLog('test', new Uint8Array()),
    code('road-refused'),
  )
})
