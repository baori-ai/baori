import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  readRunLog,
  readServerRecord,
  release,
  roadClientFor,
  rollback,
  status,
} from '../src/api.js'
import { writeServerRecord } from '../src/road/record.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject } from './release/release-projects.js'
import { fixedClock, testKey } from './release/release-support.js'
import {
  fakeNetwork,
  origin,
  policyDigest,
  serverOf,
  type Logged,
  type Reply,
} from './road/road-support.js'

const target = `sha256:${'44'.repeat(32)}`

const answers = (request: Logged): Reply =>
  request.method === 'GET' && request.url.endsWith('/fix-it')
    ? { status: 200, body: { failed_tries: 2 } }
    : request.method === 'GET'
      ? {
          status: 200,
          body: {
            releases: [
              {
                digest: `sha256:${'55'.repeat(32)}`,
                approved_at: '2026-11-25T10:00:00Z',
                serving: true,
              },
              { digest: target, approved_at: '2026-11-24T10:00:00Z', serving: false },
            ],
          },
        }
      : { status: 201 }

// @obligation UE-19
void test('UE-19: baori/api status, release and the record reader answer as the commands do', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    const network = fakeNetwork(answers)
    const seams = { ...commandSeams(scratch), fetch: network.fetch }
    const io = keep(scratch.root)
    assert.deepEqual(await status(scratch.root, seams), { server: undefined })
    assert.equal(await readServerRecord(scratch.root), undefined)
    const first = await release({ projectRoot: scratch.root }, io, seams)
    assert.deepEqual(first, { exitCode: 0 })
    assert.equal(network.log.length, 0)
    await writeServerRecord(scratch.root, {
      ...serverOf(),
      server: 'ab'.repeat(32),
      policyDigest: scratch.policy,
    })
    assert.equal((await status(scratch.root, seams)).fixItCount, 2)
    const sent = await release({ projectRoot: scratch.root, environment: 'qa' }, io, seams)
    assert.equal(sent.answer?.status, 201)
    assert.ok(network.log.some((one) => one.url === `${origin}/_baori/v1/environments/qa/desired`))
    const broken = { ...seams, fetch: fakeNetwork(() => new Error('down')).fetch }
    assert.equal((await status(scratch.root, broken)).fixItCount, undefined)
    assert.equal(typeof roadClientFor(serverOf(), network.fetch).putRollback, 'function')
  } finally {
    scratch.drop()
  }
})

// @obligation UE-18
void test('UE-18: baori/api rollback signs one strict request and returns the answer and the target', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await writeServerRecord(scratch.root, { ...serverOf(), policyDigest })
    const network = fakeNetwork(answers)
    const scopes: string[] = []
    const base = commandSeams(scratch)
    const seams = {
      ...base,
      fetch: network.fetch,
      release: {
        ...base.release,
        clock: fixedClock,
        signer: (scope: string) => {
          scopes.push(scope)
          return Promise.resolve(scratch.key.signer)
        },
      },
    }
    const done = await rollback(
      { projectRoot: scratch.root, environment: 'production' },
      keep(scratch.root),
      seams,
    )
    assert.deepEqual(done, { answer: { status: 201, sentence: 'The server stored it.' }, target })
    assert.deepEqual(scopes, ['strict'])
  } finally {
    scratch.drop()
  }
})

void test('EF-21T: baori/api readRunLog signs the read with the test key only and refuses production', async () => {
  const scratch = shopProject(testKey('ec'))
  try {
    await writeServerRecord(scratch.root, { ...serverOf(), policyDigest })
    const network = fakeNetwork(() => ({
      status: 200,
      body: {
        environment: 'staging',
        runs: [
          { run_id: 'r1', environment: 'staging', started_at: '2026-11-26T09:00:00Z', steps: [] },
        ],
        contract_version: '1',
      },
    }))
    const scopes: string[] = []
    const base = commandSeams(scratch)
    const seams = {
      ...base,
      fetch: network.fetch,
      release: {
        ...base.release,
        clock: fixedClock,
        signer: (scope: string) => {
          scopes.push(scope)
          return Promise.resolve(scratch.key.signer)
        },
      },
    }
    const io = keep(scratch.root)
    const page = await readRunLog(
      { projectRoot: scratch.root, environment: 'staging', limit: 5 },
      io,
      seams,
    )
    assert.equal(page.runs[0]?.run_id, 'r1')
    assert.deepEqual(scopes, ['test'])
    await assert.rejects(
      readRunLog({ projectRoot: scratch.root, environment: 'production', limit: 5 }, io, seams),
      { code: 'road-refused' },
    )
    assert.deepEqual(scopes, ['test'])
  } finally {
    scratch.drop()
  }
})
