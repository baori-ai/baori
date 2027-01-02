import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { existsSync, mkdtempSync, readdirSync, realpathSync, rmSync } from 'node:fs'
import { constants } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

import { environmentWith } from '../src/config.js'
import { compileAgent } from '../src/index.js'
import type { RunningWorker } from '../src/worker/index.js'
import { refuses } from './__fixtures__/compile.js'
import { context, post, startShop, stated } from './worker-support.js'

const outside = realpathSync(mkdtempSync(join(tmpdir(), 'baori-outside-')))
let worker: RunningWorker
let scratch = ''

before(async () => {
  worker = await startShop()
  const report = await post(worker, '/execute', { path: 'reports', input: {}, context })
  scratch = (report.json.output as { tmpdir: string }).tmpdir
})

after(async () => {
  await worker.stop()
  rmSync(outside, { recursive: true, force: true })
})

const tries = (what: string, target?: string) =>
  post(worker, '/execute', { path: 'triesIt', input: { what, target }, context })

/**
 * What one try answers on a worker of its own, started without coverage: coverage needs the inspector, and since Node 26
 * it turns the compile cache off before the cache asks for write permission. This process never
 * waits blocked: a sealed child of the call before may still be sending its coverage through a pipe read here.
 */
async function triesWithoutCoverage(what: string, ...target: string[]): Promise<unknown> {
  const file = fileURLToPath(new URL('./__fixtures__/worker-without-coverage.ts', import.meta.url))
  const script = await promisify(execFile)(
    process.execPath,
    ['--import', 'tsx', file, what, ...target],
    { env: environmentWith({ NODE_V8_COVERAGE: '' }), timeout: 60_000 },
  )
  return JSON.parse(script.stdout)
}

const refused: readonly [string, string, string][] = [
  ['heapSnapshot', 'v8.writeHeapSnapshot', 'made.heapsnapshot'],
  ['report', 'process.report.writeReport', 'made-report.json'],
  ['wasi', 'WASI', 'preopened'],
]

for (const [what, name, file] of refused) {
  void test(`${name} outside scratch is denied by Node and makes no file`, async () => {
    const failure = stated(await tries(what, join(outside, file)))
    assert.equal(failure.retryable, false)
    assert.match(failure.message, /TriesIt was denied \(ERR_ACCESS_DENIED\)/)
    assert.deepEqual(readdirSync(outside), [])
  })
}

for (const [what, name, file] of refused.slice(0, 2)) {
  void test(`${name} into scratch still writes there`, async () => {
    const raw = await tries(`${what}InScratch`)
    assert.equal(raw.status, 200)
    assert.equal(existsSync(join(scratch, file)), true)
  })
}

void test('module.enableCompileCache outside scratch says it failed and makes no folder', async () => {
  const folder = join(outside, 'cache')
  const answer = (await triesWithoutCoverage('compileCache', folder)) as {
    output: { got: { status: number; message: string } }
  }
  const { got } = answer.output
  assert.equal(got.status, constants.compileCacheStatus.FAILED)
  assert.match(got.message, /write permission/)
  assert.equal(existsSync(folder), false)
})

void test('process.dlopen is refused, but not with the code a denial carries, so a read retries', async () => {
  const failure = stated(await tries('addon', join(outside, 'none.node')))
  assert.match(failure.message, /TriesIt threw: Cannot load native addon/)
  assert.equal(failure.retryable, true)
})

void test('a project importing node:sqlite at the top stops at compile with a stated error', async () => {
  const root = fileURLToPath(new URL('./__fixtures__/worker-sqlite/', import.meta.url))
  const message = await refuses(compileAgent({ root, agent: 'keeps' }), 'evaluator-stopped')
  assert.match(message, /could not evaluate the mappings of keeps in app\/agents\/keeps\/Keeps\.ts/)
  assert.match(message, /it stopped on Error \[ERR_UNKNOWN_BUILTIN_MODULE\]/)
  assert.match(message, /No such built-in module: node:sqlite\. /)
  assert.match(message, /Remove or change what stopped it/)
  assert.equal(message.includes(root), false)
  assert.doesNotMatch(message, /\n/)
})

void test('inspector.open is denied by Node on a worker started without coverage', async () => {
  const answer = (await triesWithoutCoverage('inspector')) as {
    error: { message: string; retryable: boolean }
  }
  assert.equal(answer.error.retryable, false)
  assert.match(answer.error.message, /TriesIt was denied \(ERR_ACCESS_DENIED\)/)
})

void test('AC-4: a tool opening node:sqlite outside scratch by any route is refused and makes no file', async () => {
  for (const what of ['sqliteImported', 'sqliteRequired', 'sqliteBuiltin']) {
    const failure = stated(await tries(what, join(outside, `${what}.db`)))
    assert.match(failure.message, /^TriesIt threw: /)
  }
  assert.deepEqual(readdirSync(outside), [])
})
