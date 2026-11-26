import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as realApi from 'baori/api'

import { fixItLimit, stopSentence } from '../src/fix-it.js'
import { TOOL_NAMES } from '../src/index.js'
import { toolDefinitions } from '../src/schemas.js'
import { callTool, sentenceOf, type ToolDeps } from '../src/tools.js'
import {
  canary,
  deps,
  fixItFetch,
  origin,
  policyDigest,
  project,
  type Seen,
} from './mcp-support.js'

const fresh = (): Seen => ({ releases: [], rollbacks: [] })
const io = (root: string): { cwd: string; out: () => void; err: () => void } => ({
  cwd: root,
  out: () => undefined,
  err: () => undefined,
})

const run = async (
  made: ToolDeps,
  name: string,
  args?: unknown,
): Promise<{ body: Record<string, unknown>; isError: boolean }> => {
  const result = await callTool(made, name, args)
  return {
    body: JSON.parse(result.content[0]?.text ?? '') as Record<string, unknown>,
    isError: result.isError === true,
  }
}

// @obligation UE-36
// @obligation AC-49
void test('UE-36: tools/list names exactly TOOL_NAMES, each with a closed schema', () => {
  assert.deepEqual(
    toolDefinitions.map((one) => one.name),
    [...TOOL_NAMES],
  )
  for (const one of toolDefinitions) {
    assert.equal(one.inputSchema.additionalProperties, false)
    assert.ok(one.description.length > 0)
  }
})

// @obligation UE-36
// @obligation AC-49
void test('UE-36: every tool gives the same result as the CLI function it calls, on the same server answers', async () => {
  const root = project()
  try {
    const tries = fixItFetch(() => 1)
    const seen = fresh()
    const made = deps(root, tries.fetch, seen)
    const place = io(root)
    const cli = {
      status: await realApi.status(root, made.seams),
      release: await made.api.release({ projectRoot: root, sign: 'test' }, place, made.seams),
      rollback: await made.api.rollback(
        { projectRoot: root, to: `sha256:${'22'.repeat(32)}` },
        place,
        made.seams,
      ),
      fixIt: await made.api.release(
        { projectRoot: root, sign: 'test', environment: 'staging' },
        place,
        made.seams,
      ),
      tries: await (made.seams.fetch === undefined
        ? 0
        : realApi
            .roadClientFor(
              { origin: 'https://runtime.example.test', policyDigest, recordedAt: '' },
              made.seams.fetch,
            )
            .fixItCount('staging')),
    }
    const table: [string, unknown, (body: Record<string, unknown>) => void][] = [
      [
        'status',
        {},
        (body) => {
          assert.equal(body.connected, true)
          assert.equal(body.server, cli.status.server?.origin)
          assert.equal(body.failedTries, cli.status.fixItCount)
        },
      ],
      [
        'release',
        {},
        (body) => {
          assert.equal(body.exitCode, cli.release.exitCode)
          assert.deepEqual(body.answer, {
            status: 201,
            code: 'accepted',
            sentence: 'The server took it.',
          })
        },
      ],
      [
        'rollback',
        { to: `sha256:${'22'.repeat(32)}` },
        (body) => {
          assert.equal(body.target, cli.rollback.target)
          assert.equal((body.answer as { status: number }).status, cli.rollback.answer.status)
        },
      ],
      [
        'fix_it',
        {},
        (body) => {
          assert.equal(body.exitCode, cli.fixIt.exitCode)
        },
      ],
      [
        'fix_it_tries',
        {},
        (body) => {
          assert.equal(body.failedTries, cli.tries)
          assert.equal(body.stopped, false)
        },
      ],
    ]
    assert.deepEqual(
      table.map((row) => row[0]),
      [...TOOL_NAMES],
    )
    for (const [name, args, check] of table) {
      const result = await run(made, name, args)
      assert.equal(result.isError, false, name)
      check(result.body)
    }
  } finally {
    // the folder is a scratch folder under the system temp directory
  }
})

// @obligation UE-36
void test('UE-36: release and fix_it sign with the test key at staging; production release is strict', async () => {
  const root = project()
  const seen = fresh()
  const made = deps(root, fixItFetch(() => 0).fetch, seen)
  await run(made, 'fix_it')
  await run(made, 'release', { environment: 'production', image: true })
  await run(made, 'release')
  await run(made, 'rollback', { environment: 'production' })
  assert.deepEqual(seen.releases, [
    { projectRoot: root, sign: 'test', environment: 'staging' },
    { projectRoot: root, sign: 'strict', environment: 'production', image: true },
    { projectRoot: root, sign: 'test' },
  ])
  assert.deepEqual(seen.rollbacks, [{ projectRoot: root, environment: 'production' }])
})

// @obligation UE-36
// @obligation AC-50
void test('UE-36: with three failed tries fix_it refuses, releases nothing and names the sentence', async () => {
  const root = project()
  const seen = fresh()
  const made = deps(root, fixItFetch(() => fixItLimit).fetch, seen)
  const stopped = await run(made, 'fix_it')
  assert.equal(stopped.isError, true)
  assert.deepEqual(stopped.body, {
    stopped: true,
    sentence: 'Three tries failed. Check it yourself.',
  })
  assert.equal(stopSentence, 'Three tries failed. Check it yourself.')
  assert.equal((await run(made, 'release', { environment: 'staging' })).isError, true)
  assert.deepEqual(seen.releases, [])
  const tries = await run(made, 'fix_it_tries')
  assert.deepEqual(tries.body, { environment: 'staging', failedTries: 3, limit: 3, stopped: true })
  // a person releasing by hand is not blocked, and production is not held by the staging count
  await run(made, 'release', { environment: 'production' })
  assert.equal(seen.releases.length, 1)
})

// @obligation UE-36
void test('UE-36: two failed tries still release; with no server the count is zero', async () => {
  const root = project()
  const seen = fresh()
  assert.equal((await run(deps(root, fixItFetch(() => 2).fetch, seen), 'fix_it')).isError, false)
  assert.equal(seen.releases.length, 1)
  const lonely = project(false)
  const none = await run(deps(lonely, fixItFetch(() => 9).fetch, fresh()), 'fix_it_tries', {
    environment: 'production',
  })
  assert.deepEqual(none.body, {
    environment: 'production',
    failedTries: 0,
    limit: 3,
    stopped: false,
  })
  const status = await run(deps(lonely, fixItFetch(() => 9).fetch, fresh()), 'status')
  assert.deepEqual(status.body, {
    connected: false,
    sentence: 'This project is not connected to a server.',
  })
})

// @obligation UE-36
// @obligation AC-50
void test('UE-36: no result carries a key, a code or a fingerprint', async () => {
  const root = project()
  const seen = fresh()
  const made = deps(root, fixItFetch(() => 0).fetch, seen)
  const all: string[] = []
  for (const name of TOOL_NAMES) {
    const result = await callTool(made, name, {})
    all.push(JSON.stringify(result))
  }
  const text = all.join('\n')
  assert.doesNotMatch(text, new RegExp(canary, 'u'))
  assert.doesNotMatch(text, new RegExp(policyDigest, 'u'))
  assert.doesNotMatch(text, /keyid|fingerprint|code":"\d/u)
})

// @obligation UE-36
void test('UE-36: a refusal of Baori speaks in its own words and any other failure says nothing of itself', async () => {
  const root = project()
  const refusing = (error: Error): ToolDeps => ({
    ...deps(root, fixItFetch(() => 0).fetch, fresh()),
    api: {
      ...deps(root, fixItFetch(() => 0).fetch, fresh()).api,
      release: () => Promise.reject(error),
    },
  })
  const own = Object.assign(new Error('The server did not answer in 30 seconds. Try again.'), {
    name: 'RoadError',
  })
  const said = await run(refusing(own), 'release')
  assert.deepEqual(said, { isError: true, body: { sentence: own.message } })
  const other = await run(refusing(new Error(`token ${canary}`)), 'release')
  assert.deepEqual(other.body, { sentence: 'Something went wrong. Nothing was released.' })
  assert.equal(sentenceOf('not an error'), 'Something went wrong. Nothing was released.')
  assert.equal(
    sentenceOf(Object.assign(new Error(''), { name: 'BuildError' })),
    'Something went wrong. Nothing was released.',
  )
})

// @obligation UE-36
void test('UE-36: a call with a wrong tool or a wrong argument is a protocol error, not a run', async () => {
  const seen = fresh()
  const made = deps(project(), fixItFetch(() => 0).fetch, seen)
  const refused = async (name: unknown, args: unknown): Promise<number> => {
    try {
      await callTool(made, name, args)
    } catch (error) {
      return (error as { code: number }).code
    }
    return 0
  }
  assert.equal(await refused('run_log', {}), -32602)
  assert.equal(await refused('status', { path: '/etc' }), -32602)
  assert.equal(await refused('status', []), -32602)
  assert.equal(await refused('release', { environment: 5 }), -32602)
  assert.equal(await refused('release', { environment: '../x' }), -32602)
  assert.equal(await refused('rollback', { to: 'sha256:short' }), -32602)
  assert.equal(await refused('release', null), 0)
  assert.equal(await refused(undefined, {}), -32602)
  assert.equal(seen.releases.length, 1)
})

// @obligation UE-36
void test('UE-36: status and fix_it_tries read the staging count from one source', async () => {
  const root = project()
  const tries = fixItFetch(() => 2)
  const made = deps(root, tries.fetch, fresh())
  const status = await run(made, 'status', {})
  const counted = await run(made, 'fix_it_tries', {})
  assert.equal(status.body.failedTries, 2)
  assert.equal(counted.body.failedTries, 2)
  assert.equal((await realApi.status(root, made.seams)).fixItCount, 2)
  assert.deepEqual(
    new Set(tries.urls),
    new Set([`${origin}/_baori/v1/environments/staging/fix-it`]),
  )
  assert.equal((await realApi.status(project(false), made.seams)).fixItCount, undefined)
})
